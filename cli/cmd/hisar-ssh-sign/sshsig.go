package main

import (
	"bytes"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"fmt"
	"hash"
	"io"

	"golang.org/x/crypto/ssh"
)

// The SSH signature format of OpenSSH's PROTOCOL.sshsig, the one ssh-keygen -Y sign writes and git verifies.
const (
	signatureMagic   = "SSHSIG"
	signatureVersion = 1
	armorStart       = "-----BEGIN SSH SIGNATURE-----"
	armorEnd         = "-----END SSH SIGNATURE-----"
	armorLineLength  = 70

	hashAlgorithmSHA256  = "sha256"
	hashAlgorithmSHA512  = "sha512"
	defaultHashAlgorithm = hashAlgorithmSHA512
)

func createHash(hashAlgorithm string) (hash.Hash, error) {
	switch hashAlgorithm {
	case hashAlgorithmSHA256:
		return sha256.New(), nil
	case hashAlgorithmSHA512:
		return sha512.New(), nil
	}
	return nil, fmt.Errorf("unsupported hash algorithm %q (sha256 or sha512)", hashAlgorithm)
}

// hashMessage reads the whole message, as ssh-keygen does, and returns its hash.
func hashMessage(message io.Reader, hashAlgorithm string) ([]byte, error) {
	messageHash, err := createHash(hashAlgorithm)
	if err != nil {
		return nil, err
	}
	if _, err := io.Copy(messageHash, message); err != nil {
		return nil, err
	}
	return messageHash.Sum(nil), nil
}

// buildSignedData is what the key signs: the magic preamble, the namespace, an empty reserved field, the hash algorithm
// and the message's hash. Hisar's agent reads the namespace from it, so "git" makes the approval say "sign a commit".
func buildSignedData(namespace, hashAlgorithm string, messageHash []byte) []byte {
	return append([]byte(signatureMagic), ssh.Marshal(struct {
		Namespace     string
		Reserved      string
		HashAlgorithm string
		Hash          []byte
	}{namespace, "", hashAlgorithm, messageHash})...)
}

// buildSignatureBlob wraps a signature with the public key, namespace and hash algorithm a verifier needs.
func buildSignatureBlob(publicKey ssh.PublicKey, namespace, hashAlgorithm string, signature *ssh.Signature) []byte {
	return append([]byte(signatureMagic), ssh.Marshal(struct {
		Version       uint32
		PublicKey     []byte
		Namespace     string
		Reserved      string
		HashAlgorithm string
		Signature     []byte
	}{signatureVersion, publicKey.Marshal(), namespace, "", hashAlgorithm, ssh.Marshal(signature)})...)
}

// armorSignature is the blob in base64 between the BEGIN and END lines, 70 characters a line, as ssh-keygen writes it.
func armorSignature(blob []byte) []byte {
	encoded := base64.StdEncoding.EncodeToString(blob)
	var armored bytes.Buffer
	armored.WriteString(armorStart + "\n")
	for len(encoded) > armorLineLength {
		armored.WriteString(encoded[:armorLineLength] + "\n")
		encoded = encoded[armorLineLength:]
	}
	armored.WriteString(encoded + "\n" + armorEnd + "\n")
	return armored.Bytes()
}
