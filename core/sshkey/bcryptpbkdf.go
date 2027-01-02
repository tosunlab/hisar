// Copyright 2014 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.
//
// From golang.org/x/crypto/ssh/internal/bcrypt_pbkdf, which x/crypto keeps internal: OpenSSH encrypts a passphrase
// protected security key file (sk-…) with it, and x/crypto/ssh cannot parse those keys, so Hisar opens them itself.

package sshkey

import (
	"crypto/sha512"
	"errors"

	"golang.org/x/crypto/blowfish"
)

const bcryptPBKDFBlockSize = 32

// deriveBcryptPBKDF is bcrypt_pbkdf(3) from OpenBSD.
func deriveBcryptPBKDF(password, salt []byte, rounds, keyLength int) ([]byte, error) {
	if rounds < 1 {
		return nil, errors.New("sshkey: bcrypt_pbkdf: number of rounds is too small")
	}
	if len(password) == 0 {
		return nil, errors.New("sshkey: bcrypt_pbkdf: empty password")
	}
	if len(salt) == 0 || len(salt) > 1<<20 {
		return nil, errors.New("sshkey: bcrypt_pbkdf: bad salt length")
	}
	if keyLength > 1024 {
		return nil, errors.New("sshkey: bcrypt_pbkdf: key length is too large")
	}
	blockCount := (keyLength + bcryptPBKDFBlockSize - 1) / bcryptPBKDFBlockSize
	key := make([]byte, blockCount*bcryptPBKDFBlockSize)
	hash := sha512.New()
	hash.Write(password)
	passwordHash := hash.Sum(nil)
	saltHash := make([]byte, 0, sha512.Size)
	counter, block := make([]byte, 4), make([]byte, bcryptPBKDFBlockSize)
	for blockNumber := 1; blockNumber <= blockCount; blockNumber++ {
		hash.Reset()
		hash.Write(salt)
		counter[0], counter[1], counter[2], counter[3] = byte(blockNumber>>24), byte(blockNumber>>16), byte(blockNumber>>8), byte(blockNumber)
		hash.Write(counter)
		bcryptHash(block, passwordHash, hash.Sum(saltHash))
		output := make([]byte, bcryptPBKDFBlockSize)
		copy(output, block)
		for round := 2; round <= rounds; round++ {
			hash.Reset()
			hash.Write(block)
			bcryptHash(block, passwordHash, hash.Sum(saltHash))
			for index := range output {
				output[index] ^= block[index]
			}
		}
		for index, value := range output {
			key[index*blockCount+(blockNumber-1)] = value
		}
	}
	return key[:keyLength], nil
}

var bcryptMagic = []byte("OxychromaticBlowfishSwatDynamite")

func bcryptHash(output, passwordHash, saltHash []byte) {
	cipher, err := blowfish.NewSaltedCipher(passwordHash, saltHash)
	if err != nil {
		panic(err)
	}
	for range 64 {
		blowfish.ExpandKey(saltHash, cipher)
		blowfish.ExpandKey(passwordHash, cipher)
	}
	copy(output, bcryptMagic)
	for offset := 0; offset < 32; offset += 8 {
		for range 64 {
			cipher.Encrypt(output[offset:offset+8], output[offset:offset+8])
		}
	}
	// Swap bytes due to different endianness.
	for offset := 0; offset < 32; offset += 4 {
		output[offset+3], output[offset+2], output[offset+1], output[offset] = output[offset], output[offset+1], output[offset+2], output[offset+3]
	}
}
