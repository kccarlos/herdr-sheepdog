/*
 * Copyright © 2026 the Sheepdog authors
 * SPDX-License-Identifier: Apache-2.0
 * Modified for Sheepdog (2026-12-14): new file, test-only access to libsrtp's cipher and
 * authentication types and to the session keys srtp_create derives, for SwiftSRTPTests.
 *
 * Every function returns libsrtp's srtp_err_status_t as an int: 0 is success. None calls srtp_init,
 * which may run only once in a process: the library must already be initialised (SwiftSRTPTests
 * does it through SRTPSession, which calls srtp_init once).
 */
#ifndef SHEEPDOG_CLIBSRTP_TEST_SUPPORT_H
#define SHEEPDOG_CLIBSRTP_TEST_SUPPORT_H

#include <stdint.h>

/* libsrtp's own self-test (srtp_cipher_type_self_test / srtp_auth_type_self_test) of the type
 * registered under that id: 1 AES-ICM-128, 5 AES-ICM-256 (SRTP_AES_ICM_*), 3 HMAC-SHA1. */
int sdsrtp_cipher_self_test(int cipher_id);
int sdsrtp_auth_self_test(int auth_id);
/* The description the registered type gives, or NULL. */
const char *sdsrtp_cipher_description(int cipher_id);
const char *sdsrtp_auth_description(int auth_id);

/* The AES-ICM keystream for key (key_length = AES key + 14-byte salt), starting at iv
 * (XORed with the salt, as libsrtp does), written to out in pieces of at most `chunk` bytes. */
int sdsrtp_aes_icm_keystream(const uint8_t *key, int key_length, const uint8_t iv[16],
                             uint8_t *out, uint32_t length, uint32_t chunk);
/* Two keystreams from one cipher, set_iv between them: the second must not depend on the first. */
int sdsrtp_aes_icm_two_ivs(const uint8_t *key, int key_length,
                           const uint8_t iv1[16], uint8_t *out1, uint32_t length1,
                           const uint8_t iv2[16], uint8_t *out2, uint32_t length2);
/* Encrypts then decrypts data in place with a fresh cipher (decrypt with a second one). */
int sdsrtp_aes_icm_encrypt(const uint8_t *key, int key_length, const uint8_t iv[16],
                           uint8_t *data, uint32_t length);

/* HMAC-SHA1 through libsrtp's auth type: init(key), start, update(first split bytes),
 * compute(the rest). tag_length at most 20. */
int sdsrtp_hmac_sha1(const uint8_t *key, int key_length, const uint8_t *message, int length,
                     int split, uint8_t *tag, int tag_length);
/* Two tags from one auth after one init, start before each: the second must not depend on the first. */
int sdsrtp_hmac_sha1_twice(const uint8_t *key, int key_length,
                           const uint8_t *message1, int length1, uint8_t tag1[20],
                           const uint8_t *message2, int length2, uint8_t tag2[20]);

/* srtp_create with AES_CM_128_HMAC_SHA1_80 (aes256 = 0, master 30 bytes) or AES_CM_256_HMAC_SHA1_80
 * (aes256 = 1, master 46 bytes), then probes the session keys libsrtp derived for RTP: the RTP
 * cipher's keystream at IV 0 (that is, AES-CM under the session key from the session salt) and
 * the RTP auth's full 20-byte HMAC of message. */
int sdsrtp_derived_rtp_keys(int aes256, const uint8_t *master,
                            uint8_t *keystream, uint32_t keystream_length,
                            const uint8_t *message, int message_length, uint8_t tag[20]);

/* srtp_protect / srtp_protect_rtcp with AES_CM_128_HMAC_SHA1_80 or AES_CM_256_HMAC_SHA1_80 for
 * the one SSRC 0xcafebabe, as libsrtp's srtp_validate does. packet must have room for the
 * trailer; *length is updated. */
int sdsrtp_protect(int aes256, const uint8_t *master, int rtcp, uint8_t *packet, int *length);
int sdsrtp_unprotect(int aes256, const uint8_t *master, int rtcp, uint8_t *packet, int *length);

#endif
