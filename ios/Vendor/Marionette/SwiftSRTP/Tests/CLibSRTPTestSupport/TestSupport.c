/*
 * Copyright © 2026 the Sheepdog authors
 * SPDX-License-Identifier: Apache-2.0
 * Modified for Sheepdog (2026-12-14): new file, see include/CLibSRTPTestSupport.h.
 *
 * Reaches libsrtp only through its own API (the crypto kernel, the cipher and auth types, and the
 * session's stream template), so the same tests run against any crypto backend libsrtp is built
 * with.
 */
#include "CLibSRTPTestSupport.h"

#include <string.h>

#include "srtp.h"
#include "srtp_priv.h"
#include "crypto_kernel.h"
#include "cipher.h"
#include "auth.h"

/* Defined in crypto_kernel.c, which declares them in no header. */
const srtp_cipher_type_t *srtp_crypto_kernel_get_cipher_type(srtp_cipher_type_id_t id);
const srtp_auth_type_t *srtp_crypto_kernel_get_auth_type(srtp_auth_type_id_t id);

static const srtp_cipher_type_t *cipher_type(int cipher_id)
{
    return srtp_crypto_kernel_get_cipher_type((srtp_cipher_type_id_t)cipher_id);
}

static const srtp_auth_type_t *auth_type(int auth_id)
{
    return srtp_crypto_kernel_get_auth_type((srtp_auth_type_id_t)auth_id);
}

int sdsrtp_cipher_self_test(int cipher_id)
{
    const srtp_cipher_type_t *type = cipher_type(cipher_id);
    return type ? (int)srtp_cipher_type_self_test(type) : (int)srtp_err_status_bad_param;
}

int sdsrtp_auth_self_test(int auth_id)
{
    const srtp_auth_type_t *type = auth_type(auth_id);
    return type ? (int)srtp_auth_type_self_test(type) : (int)srtp_err_status_bad_param;
}

const char *sdsrtp_cipher_description(int cipher_id)
{
    const srtp_cipher_type_t *type = cipher_type(cipher_id);
    return type ? type->description : NULL;
}

const char *sdsrtp_auth_description(int auth_id)
{
    const srtp_auth_type_t *type = auth_type(auth_id);
    return type ? type->description : NULL;
}

static srtp_err_status_t new_cipher(const uint8_t *key, int key_length, srtp_cipher_t **cipher)
{
    srtp_cipher_type_id_t id = key_length == SRTP_AES_ICM_256_KEY_LEN_WSALT ? SRTP_AES_ICM_256 : SRTP_AES_ICM_128;
    srtp_err_status_t status = srtp_crypto_kernel_alloc_cipher(id, cipher, key_length, 0);
    if (status) {
        return status;
    }
    status = srtp_cipher_init(*cipher, key);
    if (status) {
        srtp_cipher_dealloc(*cipher);
        *cipher = NULL;
    }
    return status;
}

static srtp_err_status_t keystream(srtp_cipher_t *cipher, const uint8_t iv[16], uint8_t *out,
                                   uint32_t length, uint32_t chunk)
{
    uint8_t nonce[16];
    memcpy(nonce, iv, sizeof nonce);
    srtp_err_status_t status = srtp_cipher_set_iv(cipher, nonce, srtp_direction_encrypt);
    uint32_t done = 0;
    while (!status && done < length) {
        uint32_t piece = length - done < chunk ? length - done : chunk;
        status = srtp_cipher_output(cipher, out + done, &piece);
        done += piece;
    }
    return status;
}

int sdsrtp_aes_icm_keystream(const uint8_t *key, int key_length, const uint8_t iv[16],
                             uint8_t *out, uint32_t length, uint32_t chunk)
{
    srtp_cipher_t *cipher = NULL;
    srtp_err_status_t status = new_cipher(key, key_length, &cipher);
    if (status) {
        return (int)status;
    }
    status = keystream(cipher, iv, out, length, chunk ? chunk : length);
    srtp_cipher_dealloc(cipher);
    return (int)status;
}

int sdsrtp_aes_icm_two_ivs(const uint8_t *key, int key_length,
                           const uint8_t iv1[16], uint8_t *out1, uint32_t length1,
                           const uint8_t iv2[16], uint8_t *out2, uint32_t length2)
{
    srtp_cipher_t *cipher = NULL;
    srtp_err_status_t status = new_cipher(key, key_length, &cipher);
    if (status) {
        return (int)status;
    }
    status = keystream(cipher, iv1, out1, length1, length1);
    if (!status) {
        status = keystream(cipher, iv2, out2, length2, length2);
    }
    srtp_cipher_dealloc(cipher);
    return (int)status;
}

int sdsrtp_aes_icm_encrypt(const uint8_t *key, int key_length, const uint8_t iv[16],
                           uint8_t *data, uint32_t length)
{
    srtp_cipher_t *cipher = NULL;
    srtp_err_status_t status = new_cipher(key, key_length, &cipher);
    if (status) {
        return (int)status;
    }
    uint8_t nonce[16];
    memcpy(nonce, iv, sizeof nonce);
    status = srtp_cipher_set_iv(cipher, nonce, srtp_direction_encrypt);
    uint32_t moved = length;
    if (!status) {
        status = srtp_cipher_encrypt(cipher, data, &moved);
    }
    if (!status && moved != length) {
        status = srtp_err_status_cipher_fail;
    }
    srtp_cipher_dealloc(cipher);
    return (int)status;
}

static srtp_err_status_t new_hmac(const uint8_t *key, int key_length, srtp_auth_t **auth)
{
    srtp_err_status_t status = srtp_crypto_kernel_alloc_auth(SRTP_HMAC_SHA1, auth, key_length, 20);
    if (status) {
        return status;
    }
    status = srtp_auth_init(*auth, key);
    if (status) {
        srtp_auth_dealloc(*auth);
        *auth = NULL;
    }
    return status;
}

/* compute with an explicit tag length (srtp_auth_compute uses the auth's own out_len). */
static srtp_err_status_t tag_of(srtp_auth_t *auth, const uint8_t *message, int length, int split,
                                uint8_t *tag, int tag_length)
{
    srtp_err_status_t status = srtp_auth_start(auth);
    if (!status && split > 0) {
        status = srtp_auth_update(auth, message, split);
    }
    if (!status) {
        status = auth->type->compute(auth->state, message + split, length - split, tag_length, tag);
    }
    return status;
}

int sdsrtp_hmac_sha1(const uint8_t *key, int key_length, const uint8_t *message, int length,
                     int split, uint8_t *tag, int tag_length)
{
    srtp_auth_t *auth = NULL;
    srtp_err_status_t status = new_hmac(key, key_length, &auth);
    if (status) {
        return (int)status;
    }
    status = tag_of(auth, message, length, split, tag, tag_length);
    srtp_auth_dealloc(auth);
    return (int)status;
}

int sdsrtp_hmac_sha1_twice(const uint8_t *key, int key_length,
                           const uint8_t *message1, int length1, uint8_t tag1[20],
                           const uint8_t *message2, int length2, uint8_t tag2[20])
{
    srtp_auth_t *auth = NULL;
    srtp_err_status_t status = new_hmac(key, key_length, &auth);
    if (status) {
        return (int)status;
    }
    status = tag_of(auth, message1, length1, 0, tag1, 20);
    if (!status) {
        status = tag_of(auth, message2, length2, 0, tag2, 20);
    }
    srtp_auth_dealloc(auth);
    return (int)status;
}

static void policy_for(srtp_policy_t *policy, int aes256, const uint8_t *master, srtp_ssrc_type_t type)
{
    memset(policy, 0, sizeof *policy);
    if (aes256) {
        srtp_crypto_policy_set_aes_cm_256_hmac_sha1_80(&policy->rtp);
        srtp_crypto_policy_set_aes_cm_256_hmac_sha1_80(&policy->rtcp);
    } else {
        srtp_crypto_policy_set_aes_cm_128_hmac_sha1_80(&policy->rtp);
        srtp_crypto_policy_set_aes_cm_128_hmac_sha1_80(&policy->rtcp);
    }
    policy->ssrc.type = type;
    policy->ssrc.value = 0xcafebabe;
    policy->key = (unsigned char *)master;
    policy->window_size = 128;
    policy->allow_repeat_tx = 0;
}

int sdsrtp_derived_rtp_keys(int aes256, const uint8_t *master,
                            uint8_t *stream, uint32_t stream_length,
                            const uint8_t *message, int message_length, uint8_t tag[20])
{
    srtp_policy_t policy;
    policy_for(&policy, aes256, master, ssrc_any_outbound);
    srtp_t session = NULL;
    srtp_err_status_t status = srtp_create(&session, &policy);
    if (status) {
        return (int)status;
    }
    srtp_session_keys_t *keys = &session->stream_template->session_keys[0];
    static const uint8_t zero[16] = { 0 };
    status = keystream(keys->rtp_cipher, zero, stream, stream_length, stream_length);
    if (!status) {
        status = tag_of(keys->rtp_auth, message, message_length, 0, tag, 20);
    }
    srtp_dealloc(session);
    return (int)status;
}

static int transform(int aes256, const uint8_t *master, int rtcp, int protect, uint8_t *packet, int *length)
{
    srtp_policy_t policy;
    policy_for(&policy, aes256, master, ssrc_specific);
    srtp_t session = NULL;
    srtp_err_status_t status = srtp_create(&session, &policy);
    if (status) {
        return (int)status;
    }
    if (protect) {
        status = rtcp ? srtp_protect_rtcp(session, packet, length) : srtp_protect(session, packet, length);
    } else {
        status = rtcp ? srtp_unprotect_rtcp(session, packet, length) : srtp_unprotect(session, packet, length);
    }
    srtp_dealloc(session);
    return (int)status;
}

int sdsrtp_protect(int aes256, const uint8_t *master, int rtcp, uint8_t *packet, int *length)
{
    return transform(aes256, master, rtcp, 1, packet, length);
}

int sdsrtp_unprotect(int aes256, const uint8_t *master, int rtcp, uint8_t *packet, int *length)
{
    return transform(aes256, master, rtcp, 0, packet, length);
}
