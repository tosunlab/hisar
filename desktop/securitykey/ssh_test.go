package securitykey

import (
	"bytes"
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tryhisar/hisar/core/app"
	"github.com/tryhisar/hisar/core/localsocket"
	"github.com/tryhisar/hisar/core/sshagent"
	"github.com/tryhisar/hisar/core/sshkey"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
)

func createSSHKey(t *testing.T, keys *Keys, request app.SSHSecurityKeyRequest) *sshkey.SecurityKey {
	t.Helper()
	if request.Application == "" {
		request.Application = sshkey.DefaultSecurityKeyApplication
	}
	if request.UserName == "" {
		request.UserName = "openssh"
	}
	securityKey, err := keys.CreateSSHKey(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	return securityKey
}

// TestSSHKeysSignAsOpenSSHVerifies makes both key types on the software key over CTAPHID and checks their signatures
// with x/crypto/ssh's sk verifier, as sshd would.
func TestSSHKeysSignAsOpenSSHVerifies(t *testing.T) {
	for _, protocol := range []int{1, 2} {
		for _, keyType := range []string{ssh.KeyAlgoSKED25519, ssh.KeyAlgoSKECDSA256} {
			key := newSoftwareKey("", protocol)
			keys, _ := newTestKeys(key)
			securityKey := createSSHKey(t, keys, app.SSHSecurityKeyRequest{KeyType: keyType})
			if securityKey.Type != keyType || securityKey.Flags != sshkey.SecurityKeyFlagUserPresenceRequired || securityKey.Application != "ssh:" {
				t.Fatalf("%s: %+v", keyType, securityKey)
			}
			made := key.lastMakeCredential
			if made.RelyingParty["id"] != "ssh:" || made.Options["rk"] || made.Extensions[credProtectExtension] != nil || len(made.ClientDataHash) != 32 {
				t.Fatalf("%s: makeCredential %+v", keyType, made)
			}
			publicKey, _ := securityKey.PublicKey()
			data := []byte("session and userauth request")
			var touched atomic.Int32
			signature, err := keys.SignSSH(context.Background(), securityKey, data, "", func() { touched.Add(1) })
			if err != nil {
				t.Fatalf("%s protocol %d: %v", keyType, protocol, err)
			}
			if err := publicKey.Verify(data, signature); err != nil {
				t.Fatalf("%s protocol %d: %v", keyType, protocol, err)
			}
		}
	}
}

// TestResidentVerifyRequiredSSHKey: a resident, verify-required key keeps the user name and credProtect, needs the PIN to
// be made and for every signature, and its signatures say the user was verified.
func TestResidentVerifyRequiredSSHKey(t *testing.T) {
	key := newSoftwareKey("4321")
	keys, _ := newTestKeys(key)
	request := app.SSHSecurityKeyRequest{KeyType: ssh.KeyAlgoSKED25519, Application: "ssh:", UserName: "alper", IsResident: true, IsUserVerificationRequired: true}
	if _, err := keys.CreateSSHKey(context.Background(), request); !errors.Is(err, app.ErrSecurityKeyPINRequired) {
		t.Fatalf("without the PIN: %v", err)
	}
	request.PIN = "4321"
	securityKey := createSSHKey(t, keys, request)
	if !securityKey.IsResident() || !securityKey.IsUserVerificationRequired() || !securityKey.IsUserPresenceRequired() {
		t.Fatalf("flags %#x", securityKey.Flags)
	}
	made := key.lastMakeCredential
	userID, _ := made.User["id"].([]byte)
	if !made.Options["rk"] || made.User["name"] != "alper" || len(userID) != 32 || !bytes.HasPrefix(userID, []byte("alper\x00")) || made.PINAuth == nil {
		t.Fatalf("makeCredential %+v", made)
	}
	if level, _ := made.Extensions[credProtectExtension].(uint64); level != credProtectOptionalWithList {
		t.Fatalf("credProtect %v", made.Extensions[credProtectExtension])
	}
	data := []byte("git commit")
	if _, err := keys.SignSSH(context.Background(), securityKey, data, "", nil); !errors.Is(err, app.ErrSecurityKeyPINRequired) {
		t.Fatalf("a signature without the PIN: %v", err)
	}
	if _, err := keys.SignSSH(context.Background(), securityKey, data, "0000", nil); !errors.Is(err, app.ErrSecurityKeyPINInvalid) {
		t.Fatalf("a wrong PIN: %v", err)
	}
	signature, err := keys.SignSSH(context.Background(), securityKey, data, "4321", nil)
	if err != nil {
		t.Fatal(err)
	}
	publicKey, _ := securityKey.PublicKey()
	if err := publicKey.Verify(data, signature); err != nil || signature.Rest[0]&0x04 == 0 {
		t.Fatalf("the signature: %v, flags %#x", err, signature.Rest[0])
	}
}

func TestSSHKeyCreationFailures(t *testing.T) {
	withoutEdDSA := newSoftwareKey("")
	withoutEdDSA.noEdDSA = true
	keys, _ := newTestKeys(withoutEdDSA)
	if _, err := keys.CreateSSHKey(context.Background(), app.SSHSecurityKeyRequest{KeyType: ssh.KeyAlgoSKED25519, Application: "ssh:"}); !errors.Is(err, app.ErrSecurityKeyAlgorithmUnsupported) {
		t.Fatalf("Ed25519 on a key without EdDSA: %v", err)
	}
	createSSHKey(t, keys, app.SSHSecurityKeyRequest{KeyType: ssh.KeyAlgoSKECDSA256})
	if _, err := keys.CreateSSHKey(context.Background(), app.SSHSecurityKeyRequest{KeyType: ssh.KeyAlgoSKECDSA256, Application: "ssh:", IsUserVerificationRequired: true}); !errors.Is(err, app.ErrSecurityKeyPINNotSet) {
		t.Fatalf("verify-required on a key without a PIN: %v", err)
	}
	two, _ := newTestKeys(newSoftwareKey(""), newSoftwareKey(""))
	if _, err := two.CreateSSHKey(context.Background(), app.SSHSecurityKeyRequest{KeyType: ssh.KeyAlgoSKECDSA256, Application: "ssh:"}); err == nil {
		t.Fatal("a key was made with two keys connected")
	}
	none, _ := newTestKeys()
	if _, err := none.CreateSSHKey(context.Background(), app.SSHSecurityKeyRequest{KeyType: ssh.KeyAlgoSKECDSA256, Application: "ssh:"}); !errors.Is(err, app.ErrSecurityKeyNotConnected) {
		t.Fatalf("no key connected: %v", err)
	}
}

// TestSSHSignatureFindsTheKeyThatHoldsIt: of two connected keys, the one holding the key handle signs; another key, or
// none, says so; the touch is reported once the key waits for it.
func TestSSHSignatureFindsTheKeyThatHoldsIt(t *testing.T) {
	holder, other := newSoftwareKey(""), newSoftwareKey("")
	creating, _ := newTestKeys(holder)
	securityKey := createSSHKey(t, creating, app.SSHSecurityKeyRequest{KeyType: ssh.KeyAlgoSKECDSA256})
	onlyOther, _ := newTestKeys(other)
	if _, err := onlyOther.SignSSH(context.Background(), securityKey, []byte("data"), "", nil); !errors.Is(err, app.ErrSecurityKeySSHKeyNotFound) {
		t.Fatalf("another key: %v", err)
	}
	none, _ := newTestKeys()
	if _, err := none.SignSSH(context.Background(), securityKey, []byte("data"), "", nil); !errors.Is(err, app.ErrSecurityKeyNotConnected) {
		t.Fatalf("no key: %v", err)
	}
	both, _ := newTestKeys(other, holder)
	holder.mutex.Lock()
	holder.isTouchHeld = true
	holder.mutex.Unlock()
	var touches atomic.Int32
	go func() {
		for touches.Load() == 0 {
			time.Sleep(time.Millisecond)
		}
		holder.touch()
	}()
	signature, err := both.SignSSH(context.Background(), securityKey, []byte("data"), "", func() { touches.Add(1) })
	if err != nil {
		t.Fatal(err)
	}
	publicKey, _ := securityKey.PublicKey()
	if err := publicKey.Verify([]byte("data"), signature); err != nil || touches.Load() != 1 {
		t.Fatalf("%v, %d touches reported", err, touches.Load())
	}
}

// keysSigner is the agent's SecurityKeySigner over Keys, as the desktop wires it without its notice.
type keysSigner struct{ keys *Keys }

func (signer keysSigner) SignWithSecurityKey(ctx context.Context, request sshagent.SecurityKeySignRequest) (*ssh.Signature, error) {
	return signer.keys.SignSSH(ctx, request.Key, request.Data, "", nil)
}

type allowingApprover struct{ requests atomic.Int32 }

func (approver *allowingApprover) Approve(context.Context, sshagent.ApprovalRequest) (sshagent.ApprovalResult, error) {
	approver.requests.Add(1)
	return sshagent.ApprovalResult{IsAllowed: true}, nil
}

type storedKeys []sshagent.Key

func (keys storedKeys) ListKeys(context.Context) ([]sshagent.Key, error) { return keys, nil }

type anyPeer struct{}

func (anyPeer) ResolvePeer(net.Conn) (sshagent.Peer, error) { return sshagent.Peer{}, nil }

// TestSSHLoginWithSecurityKeyThroughHisarAgent logs in to an x/crypto/ssh server with each key type made on the software
// key, through Hisar's agent, which asks the key over CTAPHID after the approval.
func TestSSHLoginWithSecurityKeyThroughHisarAgent(t *testing.T) {
	for _, keyType := range []string{ssh.KeyAlgoSKED25519, ssh.KeyAlgoSKECDSA256} {
		key := newSoftwareKey("")
		keys, _ := newTestKeys(key)
		securityKey := createSSHKey(t, keys, app.SSHSecurityKeyRequest{KeyType: keyType})
		material, err := sshkey.BuildSecurityKeyMaterial(securityKey, "YubiKey")
		if err != nil {
			t.Fatal(err)
		}
		approver := &allowingApprover{}
		server := sshagent.NewServer(storedKeys{{ID: "yubikey", Title: "YubiKey", PrivateKeyPEM: material.PrivateKeyPEM}}, approver, anyPeer{})
		server.SetSecurityKeySigner(keysSigner{keys: keys})
		agentClient := serveAgent(t, server)
		publicKey, _ := securityKey.PublicKey()
		if err := loginWithAgent(t, publicKey, agentClient); err != nil {
			t.Fatalf("%s: %v", keyType, err)
		}
		if approver.requests.Load() != 1 {
			t.Fatalf("%s: %d approvals", keyType, approver.requests.Load())
		}
	}
}

func serveAgent(t *testing.T, server *sshagent.Server) agent.ExtendedAgent {
	t.Helper()
	directory, err := os.MkdirTemp("", "hsk")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(directory) })
	socketPath := filepath.Join(directory, "agent.sock")
	listener, err := localsocket.ListenUnixSocket(socketPath)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { server.Serve(ctx, listener); close(done) }()
	t.Cleanup(func() { cancel(); <-done })
	connection, err := net.Dial("unix", socketPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { connection.Close() })
	return agent.NewClient(connection)
}

// loginWithAgent runs an x/crypto/ssh server that accepts only allowedKey and logs in to it with the agent's keys.
func loginWithAgent(t *testing.T, allowedKey ssh.PublicKey, agentClient agent.ExtendedAgent) error {
	t.Helper()
	hostMaterial, err := sshkey.GenerateEd25519Key("host")
	if err != nil {
		t.Fatal(err)
	}
	hostSigner, _ := sshkey.ParseKeyMaterial(hostMaterial.PrivateKeyPEM)
	serverConfig := &ssh.ServerConfig{PublicKeyCallback: func(_ ssh.ConnMetadata, offered ssh.PublicKey) (*ssh.Permissions, error) {
		if bytes.Equal(offered.Marshal(), allowedKey.Marshal()) {
			return &ssh.Permissions{}, nil
		}
		return nil, errors.New("unknown key")
	}}
	serverConfig.AddHostKey(hostSigner)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	go func() {
		connection, err := listener.Accept()
		if err != nil {
			return
		}
		defer connection.Close()
		serverConnection, channels, requests, err := ssh.NewServerConn(connection, serverConfig)
		if err != nil {
			return
		}
		go ssh.DiscardRequests(requests)
		for channel := range channels {
			channel.Reject(ssh.Prohibited, "no channels")
		}
		serverConnection.Close()
	}()
	client, err := ssh.Dial("tcp", listener.Addr().String(), &ssh.ClientConfig{
		User: "git", Auth: []ssh.AuthMethod{ssh.PublicKeysCallback(agentClient.Signers)},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(), Timeout: 10 * time.Second,
	})
	if err != nil {
		return err
	}
	return client.Close()
}
