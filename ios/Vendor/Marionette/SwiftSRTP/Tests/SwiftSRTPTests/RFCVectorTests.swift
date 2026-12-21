// Copyright © 2026 the Sheepdog authors
// SPDX-License-Identifier: Apache-2.0
// Modified for Sheepdog (2026-12-14): new file, published test vectors for the AES-ICM, HMAC-SHA1
// and key derivation that libsrtp is built with, so that swapping its crypto backend (see
// ../../README.md) is checked against the RFCs rather than against itself.

import CLibSRTPTestSupport
import Foundation
import SwiftSRTP
import Testing

private func hex(_ text: String) -> [UInt8] {
    let digits = Array(text.filter { !$0.isWhitespace })
    precondition(digits.count % 2 == 0)
    return stride(from: 0, to: digits.count, by: 2).map { UInt8(String(digits[$0...$0 + 1]), radix: 16)! }
}

private func hexString(_ bytes: some Collection<UInt8>) -> String {
    bytes.map { String(format: "%02x", $0) }.joined()
}

/// libsrtp's AES-ICM keystream from its own cipher type: key = AES key ‖ 14-byte salt, counter =
/// (salt ‖ 0000) XOR iv, written in pieces of `chunk` bytes.
private func keystream(key: [UInt8], iv: [UInt8] = Array(repeating: 0, count: 16), length: Int, chunk: Int = 0) -> (status: Int32, bytes: [UInt8]) {
    var out = [UInt8](repeating: 0, count: length)
    let status = sdsrtp_aes_icm_keystream(key, Int32(key.count), iv, &out, UInt32(length), UInt32(chunk))
    return (status, out)
}

private func hmacSHA1(key: [UInt8], message: [UInt8], split: Int = 0, tagLength: Int = 20) -> (status: Int32, tag: [UInt8]) {
    var tag = [UInt8](repeating: 0, count: tagLength)
    let status = sdsrtp_hmac_sha1(key, Int32(key.count), message, Int32(message.count), Int32(split), &tag, Int32(tagLength))
    return (status, tag)
}

private let srtpTerminus: Int32 = 6 // srtp_err_status_terminus

/// libsrtp's srtp_init may run once per process, so the library is initialised the way the app
/// does it: through SRTPSession, whose first use calls srtp_init (and so its self-tests) once.
private func initialisedLibrary() throws {
    _ = try SRTPSession(direction: .inbound, masterKey: Data(count: SRTPSession.masterKeyLength))
}

/// One keystream block of an RFC table: the block's number counted from the offset, and its value.
typealias KeystreamBlock = (index: Int, value: String)

@Suite struct RFCVectorTests {
    // MARK: libsrtp's own self-test

    /// srtp_init loads each type, and loading runs its self-test; these run it again explicitly,
    /// for the three types the app uses. Catches a backend whose known-answer or round-trip
    /// self-test fails (libsrtp's cipher_test_cases.c and auth_test_cases.c).
    @Test func libsrtpSelfTestsPassForTheRegisteredTypes() throws {
        try initialisedLibrary()
        for (id, name) in [(Int32(1), "AES-ICM-128"), (5, "AES-ICM-256")] {
            #expect(sdsrtp_cipher_self_test(id) == 0, "\(name)")
            let description = try #require(sdsrtp_cipher_description(id))
            print("libsrtp cipher \(name): \(String(cString: description)): self-test passed")
        }
        #expect(sdsrtp_auth_self_test(3) == 0, "HMAC-SHA1")
        let description = try #require(sdsrtp_auth_description(3))
        print("libsrtp auth HMAC-SHA1: \(String(cString: description)): self-test passed")
    }

    // MARK: AES-CM keystream (RFC 3711 B.2, RFC 6188 7.1)

    /// RFC 3711 appendix B.2 (AES-128) and RFC 6188 section 7.1 (AES-256): the whole 65,282-block
    /// segment, checked at the six blocks each RFC prints, the last three after the low 16 bits of
    /// the counter pass 0xFEFF. Catches a wrong key size, byte order or counter increment.
    @Test(arguments: [
        ("AES-128, RFC 3711 B.2", "2B7E151628AED2A6ABF7158809CF4F3C", [
            (0, "E03EAD0935C95E80E166B16DD92B4EB4"), (1, "D23513162B02D0F72A43A2FE4A5F97AB"),
            (2, "41E95B3BB0A2E8DD477901E4FCA894C0"), (0xFEFF, "EC8CDF7398607CB0F2D21675EA9EA1E4"),
            (0xFF00, "362B7C3C6773516318A077D7FC5073AE"), (0xFF01, "6A2CC3787889374FBEB4C81B17BA6C44"),
        ]),
        ("AES-256, RFC 6188 7.1", "57f82fe3613fd170a85ec93c40b1f092 2ec4cb0dc025b58272147cc438944a98", [
            (0, "92bdd28a93c3f52511c677d08b5515a4"), (1, "9da71b2378a854f67050756ded165bac"),
            (2, "63c4868b7096d88421b563b8c94c9a31"), (0xFEFF, "cea518c90fd91ced9cbb18c078a54711"),
            (0xFF00, "3dbc4814f4da5f00a08772b63c6a046d"), (0xFF01, "6eb246913062a16891433e97dd01a57f"),
        ]),
    ] as [(String, String, [KeystreamBlock])])
    func aesCMKeystream(name: String, sessionKey: String, blocks: [KeystreamBlock]) throws {
        try initialisedLibrary()
        let key = hex(sessionKey) + hex("F0F1F2F3F4F5F6F7F8F9FAFBFCFD") // session salt, unshifted
        let length = 65_282 * 16
        // One call, then pieces of an odd size so that every call but the first starts mid-block.
        for chunk in [0, 1_000] {
            let (status, stream) = keystream(key: key, length: length, chunk: chunk)
            #expect(status == 0, "\(name), chunk \(chunk)")
            for block in blocks {
                #expect(hexString(stream[(block.index * 16)..<(block.index * 16 + 16)]) == block.value.lowercased(),
                        "\(name), block \(String(block.index, radix: 16)), chunk \(chunk)")
            }
        }
    }

    /// SRTP's counter is 16 bits wide (RFC 3711 4.1.1): libsrtp refuses to run it past 0xFFFF
    /// blocks rather than let it carry into the packet index, which would repeat keystream across
    /// packets. Catches a backend whose counter silently carries (a plain 128-bit CTR mode does).
    @Test func refusesToRunTheBlockCounterPastSixteenBits() throws {
        try initialisedLibrary()
        let key = hex("2B7E151628AED2A6ABF7158809CF4F3C F0F1F2F3F4F5F6F7F8F9FAFBFCFD")
        #expect(keystream(key: key, length: 0xFFFF * 16).status == 0)
        #expect(keystream(key: key, length: 0xFFFF * 16 + 1).status == srtpTerminus)
        // Counted across calls too, not only within one.
        #expect(keystream(key: key, length: 0xFFFF * 16 + 1, chunk: 4_096).status == srtpTerminus)
    }

    /// One cipher serves every packet of a stream, with set_iv per packet. Catches a backend that
    /// carries the previous packet's partial block (or counter) into the next packet's keystream.
    @Test func eachIVStartsAFreshKeystream() throws {
        try initialisedLibrary()
        let key = hex("57f82fe3613fd170a85ec93c40b1f092 2ec4cb0dc025b58272147cc438944a98 0102030405060708090a0b0c0d0e")
        let first = hex("000000000000cafebabe00000001 0000")
        let second = hex("000000000000cafebabe00000002 0000")
        for firstLength in [7, 16, 23] {
            var out1 = [UInt8](repeating: 0, count: firstLength)
            var out2 = [UInt8](repeating: 0, count: 40)
            #expect(sdsrtp_aes_icm_two_ivs(key, Int32(key.count), first, &out1, UInt32(firstLength), second, &out2, 40) == 0)
            #expect(out2 == keystream(key: key, iv: second, length: 40).bytes, "after \(firstLength) bytes")
            #expect(out1 == Array(keystream(key: key, iv: first, length: 40).bytes.prefix(firstLength)))
        }
    }

    /// Encryption is data XOR keystream. Catches a backend that writes the keystream (or
    /// anything else) over the data instead of combining it.
    @Test func encryptionIsTheKeystreamXoredIn() throws {
        try initialisedLibrary()
        let key = hex("2B7E151628AED2A6ABF7158809CF4F3C F0F1F2F3F4F5F6F7F8F9FAFBFCFD")
        let iv = hex("00000000000000000000000000050000")
        let plain = (0..<53).map { UInt8(truncatingIfNeeded: $0 &* 37 &+ 11) }
        var data = plain
        #expect(sdsrtp_aes_icm_encrypt(key, Int32(key.count), iv, &data, UInt32(data.count)) == 0)
        let stream = keystream(key: key, iv: iv, length: plain.count).bytes
        #expect(data == zip(plain, stream).map { $0 ^ $1 })
        #expect(sdsrtp_aes_icm_encrypt(key, Int32(key.count), iv, &data, UInt32(data.count)) == 0)
        #expect(data == plain)
    }

    // MARK: HMAC-SHA1 (RFC 2202; RFC 3711 itself gives none)

    /// RFC 2202 section 3, the cases whose key fits libsrtp's 20-byte limit, whole and fed in two
    /// pieces (update, then compute), and truncated to SRTP's 80-bit tag. Catches a wrong hash,
    /// key handling, or a lost update.
    @Test(arguments: [
        ("case 1", "0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b", Array("Hi There".utf8), "b617318655057264e28bc0b6fb378c8ef146be00"),
        ("case 2", hexString(Array("Jefe".utf8)), Array("what do ya want for nothing?".utf8), "effcdf6ae5eb2fa2d27416d5f184df9c259a7c79"),
        ("case 3", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", [UInt8](repeating: 0xdd, count: 50), "125d7342b9ac11cd91a39af48aa17b4f63f175d3"),
        ("case 5", "0c0c0c0c0c0c0c0c0c0c0c0c0c0c0c0c0c0c0c0c", Array("Test With Truncation".utf8), "4c1a03424b55e07fe7f27be1d58bb9324a9a5a04"),
    ] as [(String, String, [UInt8], String)])
    func hmacSHA1RFC2202(name: String, key: String, message: [UInt8], digest: String) throws {
        try initialisedLibrary()
        for split in [0, 3, message.count] {
            let (status, tag) = hmacSHA1(key: hex(key), message: message, split: split)
            #expect(status == 0, "\(name), split \(split)")
            #expect(hexString(tag) == digest, "\(name), split \(split)")
        }
        let (status, short) = hmacSHA1(key: hex(key), message: message, tagLength: 10)
        #expect(status == 0)
        #expect(hexString(short) == String(digest.prefix(20)), "\(name), 80-bit tag")
    }

    /// One auth serves every packet, with start per packet. Catches a backend whose start does not
    /// return to the keyed initial state, so a tag depends on the packets before it.
    @Test func eachStartBeginsAFreshTag() throws {
        try initialisedLibrary()
        let key = hex("0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b")
        let other = Array("what do ya want for nothing?".utf8)
        let hiThere = Array("Hi There".utf8)
        var first = [UInt8](repeating: 0, count: 20)
        var second = [UInt8](repeating: 0, count: 20)
        #expect(sdsrtp_hmac_sha1_twice(key, 20, other, Int32(other.count), &first, hiThere, Int32(hiThere.count), &second) == 0)
        #expect(hexString(second) == "b617318655057264e28bc0b6fb378c8ef146be00")
        #expect(first == hmacSHA1(key: key, message: other).tag)
    }

    /// libsrtp's HMAC refuses what it cannot do: a key or a tag longer than SHA-1's 20 bytes.
    /// Catches a backend that quietly accepts them.
    @Test func refusesOversizedKeysAndTags() throws {
        try initialisedLibrary()
        #expect(hmacSHA1(key: [UInt8](repeating: 1, count: 21), message: [1, 2, 3]).status != 0)
        #expect(hmacSHA1(key: [UInt8](repeating: 1, count: 20), message: [1, 2, 3], tagLength: 21).status != 0)
    }

    // MARK: Key derivation (RFC 3711 B.3, RFC 6188 7.2), through srtp_create

    /// srtp_create derives the session keys (srtp.c's KDF over the cipher). Their effect is
    /// checked against the RFCs' session keys: the RTP cipher's keystream at IV 0 is AES-CM under
    /// the RFC's cipher key from the RFC's cipher salt, and the RTP auth's HMAC is keyed with the
    /// RFC's auth key (its first 20 bytes, which is all HMAC-SHA1-80 uses). Catches a KDF that
    /// computes any of the three session keys wrongly.
    @Test(arguments: [
        ("AES-128, RFC 3711 B.3", false, "E1F97A0D3E018BE0D64FA32C06DE4139", "0EC675AD498AFEEBB6960B3AABE6",
         "C61E7A93744F39EE10734AFE3FF7A087", "30CBBC08863D8C85D49DB34A9AE1", "CEBE321F6FF7716B6FD4AB49AF256A156D38BAA4"),
        ("AES-256, RFC 6188 7.2", true, "f0f04914b513f2763a1b1fa130f10e29 98f6f6e43e4309d1e622a0e332b9f1b6", "3b04803de51ee7c96423ab5b78d2",
         "5ba1064e30ec51613cad926c5a28ef73 1ec7fb397f70a960653caf06554cd8c4", "fa31791685ca444a9e07c6c64e93", "fd9c32d39ed5fbb5a9dc96b30818454d1313dc05"),
    ] as [(String, Bool, String, String, String, String, String)])
    func keyDerivation(name: String, aes256: Bool, masterKey: String, masterSalt: String, cipherKey: String, cipherSalt: String, authKey: String) throws {
        try initialisedLibrary()
        let master = hex(masterKey) + hex(masterSalt)
        let message = Array("RTP packet authenticated with the derived key".utf8)
        var derivedStream = [UInt8](repeating: 0, count: 48)
        var derivedTag = [UInt8](repeating: 0, count: 20)
        #expect(sdsrtp_derived_rtp_keys(aes256 ? 1 : 0, master, &derivedStream, 48, message, Int32(message.count), &derivedTag) == 0, "\(name)")
        #expect(derivedStream == ReferenceSRTP.aesCTR(key: Data(hex(cipherKey)), counter: Data(hex(cipherSalt) + [0, 0]), length: 48).map { $0 }, "\(name): cipher key and salt")
        #expect(derivedTag == hmacSHA1(key: hex(authKey), message: message).tag, "\(name): auth key")
    }

    // MARK: Whole packets (libsrtp's srtp_validate and srtp_validate_aes_256)

    /// The reference packets of libsrtp's own driver (test/srtp_driver.c), whose master keys are
    /// RFC 3711 B.3's (AES-128) and RFC 6188 7.2's (AES-256, the profile the app uses): protect gives
    /// exactly the reference SRTP or SRTCP packet, and unprotect gives the plaintext back. Catches any
    /// change in what goes on the wire.
    @Test(arguments: [
        ("SRTP, AES-128", false, false,
         "800f1234decafbadcafebabeabababababababababababababababab",
         "800f1234decafbadcafebabe4e55dc4ce79978d88ca4d215949d2402b78d6acc99ea179b8dbb"),
        ("SRTCP, AES-128", false, true,
         "81c8000bcafebabeabababababababababababababababab",
         "81c8000bcafebabe7128035be487b9bdbef89041f977a5a880000001993e08cd54d6c1230798"),
        ("SRTP, AES-256", true, false,
         "800f1234decafbadcafebabeabababababababababababababababab",
         "800f1234decafbadcafebabef1d9de17ff251ff1aa007774b0b4b40da08d9d9a5b3a55d8873b"),
    ] as [(String, Bool, Bool, String, String)])
    func knownAnswerPackets(name: String, aes256: Bool, rtcp: Bool, plaintext: String, ciphertext: String) throws {
        try initialisedLibrary()
        let master = aes256
            ? hex("f0f04914b513f2763a1b1fa130f10e29 98f6f6e43e4309d1e622a0e332b9f1b6 3b04803de51ee7c96423ab5b78d2")
            : hex("e1f97a0d3e018be0d64fa32c06de4139 0ec675ad498afeebb6960b3aabe6")
        let clear = hex(plaintext)
        var packet = clear + [UInt8](repeating: 0, count: 64)
        var length = Int32(clear.count)
        #expect(sdsrtp_protect(aes256 ? 1 : 0, master, rtcp ? 1 : 0, &packet, &length) == 0, "\(name)")
        #expect(hexString(packet.prefix(Int(length))) == ciphertext, "\(name): protect")

        var sealed = hex(ciphertext)
        var sealedLength = Int32(sealed.count)
        #expect(sdsrtp_unprotect(aes256 ? 1 : 0, master, rtcp ? 1 : 0, &sealed, &sealedLength) == 0, "\(name)")
        #expect(hexString(sealed.prefix(Int(sealedLength))) == plaintext, "\(name): unprotect")
    }

    /// The same AES-256 reference packet through the app's own wrapper (`SRTPSession`, which always
    /// uses AES_CM_256_HMAC_SHA1_80). Catches a change in the wrapper's policy as well.
    @Test func sessionWrapperMatchesTheAES256ReferencePacket() throws {
        try initialisedLibrary()
        let master = Data(hex("f0f04914b513f2763a1b1fa130f10e29 98f6f6e43e4309d1e622a0e332b9f1b6 3b04803de51ee7c96423ab5b78d2"))
        let clear = Data(hex("800f1234decafbadcafebabeabababababababababababababababab"))
        let reference = Data(hex("800f1234decafbadcafebabef1d9de17ff251ff1aa007774b0b4b40da08d9d9a5b3a55d8873b"))
        #expect(try SRTPSession(direction: .outbound, masterKey: master).protect(clear) == reference)
        #expect(try SRTPSession(direction: .inbound, masterKey: master).unprotect(reference) == clear)
    }
}
