/*
 * hmac_cc.c
 *
 * Implementation of hmac srtp_auth_type_t that leverages CommonCrypto
 *
 * John A. Foley
 * Cisco Systems, Inc.
 *
 * Modified for Sheepdog (2026-12-14): libsrtp's hmac_ossl.c, with Apple's
 * CommonCrypto HMAC (CCHmacInit, CCHmacUpdate and CCHmacFinal with
 * kCCHmacAlgSHA1) in place of OpenSSL, so that no SHA-1 or HMAC is compiled
 * into the app. As libsrtp's own hmac.c does, it refuses keys and tags longer
 * than 20 octets.
 */
/*
 *
 * Copyright(c) 2013-2017, Cisco Systems, Inc.
 * All rights reserved.
 *
 * SPDX-License-Identifier: BSD-3-Clause
 *
 * Redistribution and use in source and binary forms, with or without
 * modification, are permitted provided that the following conditions
 * are met:
 *
 *   Redistributions of source code must retain the above copyright
 *   notice, this list of conditions and the following disclaimer.
 *
 *   Redistributions in binary form must reproduce the above
 *   copyright notice, this list of conditions and the following
 *   disclaimer in the documentation and/or other materials provided
 *   with the distribution.
 *
 *   Neither the name of the Cisco Systems, Inc. nor the names of its
 *   contributors may be used to endorse or promote products derived
 *   from this software without specific prior written permission.
 *
 * THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS
 * "AS IS" AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT
 * LIMITED TO, THE IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS
 * FOR A PARTICULAR PURPOSE ARE DISCLAIMED. IN NO EVENT SHALL THE
 * COPYRIGHT HOLDERS OR CONTRIBUTORS BE LIABLE FOR ANY DIRECT,
 * INDIRECT, INCIDENTAL, SPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES
 * (INCLUDING, BUT NOT LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR
 * SERVICES; LOSS OF USE, DATA, OR PROFITS; OR BUSINESS INTERRUPTION)
 * HOWEVER CAUSED AND ON ANY THEORY OF LIABILITY, WHETHER IN CONTRACT,
 * STRICT LIABILITY, OR TORT (INCLUDING NEGLIGENCE OR OTHERWISE)
 * ARISING IN ANY WAY OUT OF THE USE OF THIS SOFTWARE, EVEN IF ADVISED
 * OF THE POSSIBILITY OF SUCH DAMAGE.
 *
 */

#ifdef HAVE_CONFIG_H
#include <config.h>
#endif

#include "auth.h"
#include "alloc.h"
#include "err.h" /* for srtp_debug */
#include "auth_test_cases.h"
#include <CommonCrypto/CommonHMAC.h>

#define SHA1_DIGEST_SIZE 20

/* the debug module for authentication */

srtp_debug_module_t srtp_mod_hmac = {
    0,                        /* debugging is off by default */
    "hmac sha-1 commoncrypto" /* printable name for module   */
};

/*
 * CommonCrypto has no way to return an HMAC context to its keyed initial
 * state, so the key is kept and start keys the context again.
 */
typedef struct {
    CCHmacContext ctx;
    uint8_t key[SHA1_DIGEST_SIZE];
    int key_len;
} srtp_hmac_cc_ctx_t;

static srtp_err_status_t srtp_hmac_cc_alloc(srtp_auth_t **a,
                                         int key_len,
                                         int out_len)
{
    extern const srtp_auth_type_t srtp_hmac;
    srtp_hmac_cc_ctx_t *hmac;

    debug_print(srtp_mod_hmac, "allocating auth func with key length %d",
                key_len);
    debug_print(srtp_mod_hmac, "                          tag length %d",
                out_len);

    /* check key length - note that we don't support keys larger
     * than 20 bytes yet */
    if (key_len > SHA1_DIGEST_SIZE) {
        return srtp_err_status_bad_param;
    }

    /* check output length - should be less than 20 bytes */
    if (out_len > SHA1_DIGEST_SIZE) {
        return srtp_err_status_bad_param;
    }

    *a = (srtp_auth_t *)srtp_crypto_alloc(sizeof(srtp_auth_t));
    if (*a == NULL) {
        return srtp_err_status_alloc_fail;
    }

    hmac = (srtp_hmac_cc_ctx_t *)srtp_crypto_alloc(sizeof(srtp_hmac_cc_ctx_t));
    if (hmac == NULL) {
        srtp_crypto_free(*a);
        *a = NULL;
        return srtp_err_status_alloc_fail;
    }

    /* set pointers */
    (*a)->state = hmac;
    (*a)->type = &srtp_hmac;
    (*a)->out_len = out_len;
    (*a)->key_len = key_len;
    (*a)->prefix_len = 0;

    return srtp_err_status_ok;
}

static srtp_err_status_t srtp_hmac_cc_dealloc(srtp_auth_t *a)
{
    srtp_hmac_cc_ctx_t *hmac = (srtp_hmac_cc_ctx_t *)a->state;

    if (hmac) {
        /* zeroize entire state*/
        octet_string_set_to_zero(hmac, sizeof(srtp_hmac_cc_ctx_t));

        srtp_crypto_free(hmac);
    }

    /* zeroize entire state*/
    octet_string_set_to_zero(a, sizeof(srtp_auth_t));

    /* free memory */
    srtp_crypto_free(a);

    return srtp_err_status_ok;
}

static srtp_err_status_t srtp_hmac_cc_start(void *statev)
{
    srtp_hmac_cc_ctx_t *hmac = (srtp_hmac_cc_ctx_t *)statev;

    CCHmacInit(&hmac->ctx, kCCHmacAlgSHA1, hmac->key, (size_t)hmac->key_len);

    return srtp_err_status_ok;
}

static srtp_err_status_t srtp_hmac_cc_init(void *statev,
                                        const uint8_t *key,
                                        int key_len)
{
    srtp_hmac_cc_ctx_t *hmac = (srtp_hmac_cc_ctx_t *)statev;

    /*
     * check key length - note that we don't support keys larger
     * than 20 bytes yet
     */
    if (key_len < 0 || key_len > SHA1_DIGEST_SIZE) {
        return srtp_err_status_bad_param;
    }

    octet_string_set_to_zero(hmac->key, sizeof(hmac->key));
    memcpy(hmac->key, key, (size_t)key_len);
    hmac->key_len = key_len;
    CCHmacInit(&hmac->ctx, kCCHmacAlgSHA1, hmac->key, (size_t)hmac->key_len);

    return srtp_err_status_ok;
}

static srtp_err_status_t srtp_hmac_cc_update(void *statev,
                                          const uint8_t *message,
                                          int msg_octets)
{
    srtp_hmac_cc_ctx_t *hmac = (srtp_hmac_cc_ctx_t *)statev;

    debug_print(srtp_mod_hmac, "input: %s",
                srtp_octet_string_hex_string(message, msg_octets));

    if (msg_octets < 0) {
        return srtp_err_status_bad_param;
    }

    CCHmacUpdate(&hmac->ctx, message, (size_t)msg_octets);

    return srtp_err_status_ok;
}

static srtp_err_status_t srtp_hmac_cc_compute(void *statev,
                                           const uint8_t *message,
                                           int msg_octets,
                                           int tag_len,
                                           uint8_t *result)
{
    srtp_hmac_cc_ctx_t *hmac = (srtp_hmac_cc_ctx_t *)statev;
    uint8_t hash_value[SHA1_DIGEST_SIZE];
    int i;

    debug_print(srtp_mod_hmac, "input: %s",
                srtp_octet_string_hex_string(message, msg_octets));

    /* check tag length, return error if we can't provide the value expected */
    if (tag_len < 0 || tag_len > SHA1_DIGEST_SIZE || msg_octets < 0) {
        return srtp_err_status_bad_param;
    }

    /* hash message, copy output into H */
    CCHmacUpdate(&hmac->ctx, message, (size_t)msg_octets);
    CCHmacFinal(&hmac->ctx, hash_value);

    /* copy hash_value to *result */
    for (i = 0; i < tag_len; i++) {
        result[i] = hash_value[i];
    }

    debug_print(srtp_mod_hmac, "output: %s",
                srtp_octet_string_hex_string(hash_value, tag_len));

    octet_string_set_to_zero(hash_value, sizeof(hash_value));

    return srtp_err_status_ok;
}

static const char srtp_hmac_cc_description[] =
    "hmac sha-1 authentication function using CommonCrypto";

/*
 * srtp_auth_type_t hmac is the hmac metaobject
 */

const srtp_auth_type_t srtp_hmac = {
    srtp_hmac_cc_alloc,       /* */
    srtp_hmac_cc_dealloc,     /* */
    srtp_hmac_cc_init,        /* */
    srtp_hmac_cc_compute,     /* */
    srtp_hmac_cc_update,      /* */
    srtp_hmac_cc_start,       /* */
    srtp_hmac_cc_description, /* */
    &srtp_hmac_test_case_0,   /* */
    SRTP_HMAC_SHA1            /* */
};
