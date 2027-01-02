package sshcert

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/tryhisar/hisar/core/item"
	"github.com/tryhisar/hisar/core/sshkey"
	"golang.org/x/crypto/ssh"
)

var testNow = time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)

// deterministicReader is a fixed byte stream, so a certificate's nonce and serial, and with them its bytes, are the same
// on every run.
type deterministicReader struct {
	counter uint64
	buffer  []byte
}

func (reader *deterministicReader) Read(output []byte) (int, error) {
	for len(reader.buffer) < len(output) {
		block := sha256.Sum256([]byte{byte(reader.counter), byte(reader.counter >> 8), 'h', 'i', 's', 'a', 'r'})
		reader.buffer = append(reader.buffer, block[:]...)
		reader.counter++
	}
	copy(output, reader.buffer)
	reader.buffer = reader.buffer[len(output):]
	return len(output), nil
}

// createSeedSigner is an Ed25519 signer from a fixed seed.
func createSeedSigner(t *testing.T, seed byte) ssh.Signer {
	t.Helper()
	signer, err := ssh.NewSignerFromKey(ed25519.NewKeyFromSeed(bytes.Repeat([]byte{seed}, ed25519.SeedSize)))
	if err != nil {
		t.Fatal(err)
	}
	return signer
}

// createKeyItem is an ssh-key item with a new key of keyType.
func createKeyItem(t *testing.T, title, keyType string) (*item.Item, ssh.Signer) {
	t.Helper()
	var material *sshkey.KeyMaterial
	var err error
	switch keyType {
	case "rsa":
		material, err = sshkey.GenerateRSAKey(2048, title)
	default:
		material, err = sshkey.GenerateEd25519Key(title)
	}
	if err != nil {
		t.Fatal(err)
	}
	signer, err := sshkey.ParseKeyMaterial(material.PrivateKeyPEM)
	if err != nil {
		t.Fatal(err)
	}
	keyItem := &item.Item{
		ID:       title,
		Overview: item.Overview{Title: title, Category: item.CategorySSHKey, PublicKey: material.AuthorizedKey, Fingerprint: material.Fingerprint, KeyType: material.KeyType},
		Details:  item.Details{PrivateKey: string(material.PrivateKeyPEM)},
	}
	return keyItem, signer
}

// startSSHServer serves SSH on a local port with the authority as its only trusted user CA (TrustedUserCAKeys), checking
// certificates at the time clock gives; it returns the address and the principals each login used.
func startSSHServer(t *testing.T, authority ssh.PublicKey, clock func() time.Time) string {
	t.Helper()
	checker := &ssh.CertChecker{
		IsUserAuthority: func(key ssh.PublicKey) bool { return bytes.Equal(key.Marshal(), authority.Marshal()) },
		Clock:           clock,
	}
	config := &ssh.ServerConfig{
		PublicKeyCallback: func(metadata ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
			if _, isCertificate := key.(*ssh.Certificate); !isCertificate {
				return nil, errors.New("only certificates")
			}
			return checker.Authenticate(metadata, key)
		},
	}
	config.AddHostKey(createSeedSigner(t, 99))
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	go func() {
		for {
			connection, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer connection.Close()
				serverConnection, channels, requests, err := ssh.NewServerConn(connection, config)
				if err != nil {
					return
				}
				go ssh.DiscardRequests(requests)
				for channel := range channels {
					channel.Reject(ssh.Prohibited, "no channels")
				}
				serverConnection.Close()
			}()
		}
	}()
	return listener.Addr().String()
}

func connectSSH(address, user string, signer ssh.Signer) error {
	client, err := ssh.Dial("tcp", address, &ssh.ClientConfig{
		User:            user,
		Auth:            []ssh.AuthMethod{ssh.PublicKeys(signer)},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         5 * time.Second,
	})
	if err != nil {
		return err
	}
	return client.Close()
}
