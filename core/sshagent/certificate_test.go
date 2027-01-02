package sshagent

import (
	"bytes"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/tryhisar/hisar/core/sshcert"
	"golang.org/x/crypto/ssh"
)

// startCertificateServer serves SSH trusting only the authority's user certificates, as sshd with TrustedUserCAKeys does.
func startCertificateServer(t *testing.T, authority ssh.PublicKey) string {
	t.Helper()
	checker := &ssh.CertChecker{IsUserAuthority: func(key ssh.PublicKey) bool { return bytes.Equal(key.Marshal(), authority.Marshal()) }}
	config := &ssh.ServerConfig{
		PublicKeyCallback: func(metadata ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
			if _, isCertificate := key.(*ssh.Certificate); !isCertificate {
				return nil, errors.New("only certificates")
			}
			return checker.Authenticate(metadata, key)
		},
	}
	config.AddHostKey(generateHostSigner(t))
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

func issueTestCertificate(t *testing.T, authority ssh.Signer, key ssh.PublicKey, principal string, issuedAt time.Time, validity time.Duration) string {
	t.Helper()
	policy := sshcert.NewPolicy([]string{principal})
	certificate, err := sshcert.IssueUserCertificate(authority, policy, key, sshcert.UserRequest{KeyID: "alper@example.com (Work)", Validity: validity}, issuedAt, nil)
	if err != nil {
		t.Fatal(err)
	}
	return sshcert.Format(certificate)
}

// A key with a current certificate is offered twice, the certificate first; a server that trusts only the authority lets
// it in through the agent, with the same approval as the key. An expired certificate is not offered and signs nothing.
func TestAgentOffersCurrentCertificates(t *testing.T) {
	materials := getTestMaterials()
	authority := generateHostSigner(t)
	for _, name := range []string{"ed25519", "rsa"} {
		t.Run(name, func(t *testing.T) {
			key := createTestKey(t, "id-"+name, "Work", materials[name])
			publicKey := getPublicKey(t, key)
			now := time.Now()
			current := issueTestCertificate(t, authority, publicKey, "git", now, time.Hour)
			expired := issueTestCertificate(t, authority, publicKey, "git", now.Add(-3*time.Hour), time.Hour)
			otherKey := getPublicKey(t, createTestKey(t, "other", "Other", materials["ecdsa"]))
			foreign := issueTestCertificate(t, authority, otherKey, "git", now, time.Hour)
			key.Certificates = []string{expired, current, foreign, "not a certificate"}
			fixture := startAgent(t, []Key{key})

			agentKeys, err := fixture.dialAgent(t).List()
			if err != nil {
				t.Fatal(err)
			}
			if len(agentKeys) != 2 {
				t.Fatalf("listed %d identities, want the certificate and the key", len(agentKeys))
			}
			currentCertificate, err := sshcert.Parse(current)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(agentKeys[0].Blob, currentCertificate.Marshal()) || agentKeys[0].Comment != "Work (certificate)" {
				t.Errorf("first identity %s %q, want the current certificate", agentKeys[0].Format, agentKeys[0].Comment)
			}
			if !bytes.Equal(agentKeys[1].Blob, publicKey.Marshal()) {
				t.Error("second identity is not the plain key")
			}

			address := startCertificateServer(t, authority.PublicKey())
			if err := fixture.connectSSH(t, address); err != nil {
				t.Fatalf("certificate login through the agent: %v", err)
			}
			request := fixture.approver.getLastRequest(t)
			if request.KeyID != key.ID || request.Fingerprint != ssh.FingerprintSHA256(publicKey) {
				t.Errorf("approval for %+v, want the key %s", request, ssh.FingerprintSHA256(publicKey))
			}

			expiredCertificate, err := sshcert.Parse(expired)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := fixture.dialAgent(t).Sign(expiredCertificate, []byte("data")); err == nil {
				t.Error("the agent signed for an expired certificate")
			}
		})
	}
}

// Once the certificate expires while the agent runs, the agent stops offering it and the server refuses the plain key.
func TestAgentDropsCertificateWhenItExpires(t *testing.T) {
	authority := generateHostSigner(t)
	key := createTestKey(t, "id", "Work", getTestMaterials()["ed25519"])
	now := time.Now()
	key.Certificates = []string{issueTestCertificate(t, authority, getPublicKey(t, key), "git", now, time.Hour)}
	fixture := startAgent(t, []Key{key})
	address := startCertificateServer(t, authority.PublicKey())
	if err := fixture.connectSSH(t, address); err != nil {
		t.Fatalf("login with the certificate: %v", err)
	}
	fixture.server.mutex.Lock()
	fixture.server.getNow = func() time.Time { return now.Add(2 * time.Hour) }
	fixture.server.mutex.Unlock()
	agentKeys, err := fixture.dialAgent(t).List()
	if err != nil {
		t.Fatal(err)
	}
	if len(agentKeys) != 1 {
		t.Errorf("listed %d identities after expiry, want the plain key only", len(agentKeys))
	}
	if err := fixture.connectSSH(t, address); err == nil {
		t.Error("signed in after the certificate expired")
	}
}
