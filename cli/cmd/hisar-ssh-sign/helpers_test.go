package main

import (
	"bytes"
	"context"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tryhisar/hisar/core/localsocket"
	"github.com/tryhisar/hisar/core/sshagent"
	"github.com/tryhisar/hisar/core/sshkey"
)

// runAsProgramEnvironment makes the test binary hisar-ssh-sign itself, so git can run it as gpg.ssh.program.
const runAsProgramEnvironment = "HISAR_SSH_SIGN_TEST_RUN_AS_PROGRAM"

func TestMain(m *testing.M) {
	if os.Getenv(runAsProgramEnvironment) == "1" {
		os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
	}
	os.Exit(m.Run())
}

type fakeKeySource struct{ keys []sshagent.Key }

func (source *fakeKeySource) ListKeys(context.Context) ([]sshagent.Key, error) {
	return source.keys, nil
}

type recordingApprover struct {
	mutex       sync.Mutex
	isApproving bool
	requests    []sshagent.ApprovalRequest
}

func (approver *recordingApprover) Approve(_ context.Context, request sshagent.ApprovalRequest) (sshagent.ApprovalResult, error) {
	approver.mutex.Lock()
	defer approver.mutex.Unlock()
	approver.requests = append(approver.requests, request)
	return sshagent.ApprovalResult{IsAllowed: approver.isApproving}, nil
}

func (approver *recordingApprover) setApproving(isApproving bool) {
	approver.mutex.Lock()
	defer approver.mutex.Unlock()
	approver.isApproving = isApproving
}

func (approver *recordingApprover) listRequests() []sshagent.ApprovalRequest {
	approver.mutex.Lock()
	defer approver.mutex.Unlock()
	return append([]sshagent.ApprovalRequest(nil), approver.requests...)
}

type fakePeerResolver struct{}

func (fakePeerResolver) ResolvePeer(net.Conn) (sshagent.Peer, error) { return sshagent.Peer{}, nil }

// startHisarAgent serves Hisar's SSH agent with keys on a socket HISAR_SSH_AGENT_SOCKET names for the test.
func startHisarAgent(t *testing.T, materials ...*sshkey.KeyMaterial) *recordingApprover {
	t.Helper()
	return startHisarAgentSigning(t, nil, materials...)
}

// startHisarAgentSigning also lets security key SSH keys sign with signer.
func startHisarAgentSigning(t *testing.T, signer sshagent.SecurityKeySigner, materials ...*sshkey.KeyMaterial) *recordingApprover {
	t.Helper()
	var keys []sshagent.Key
	for index, material := range materials {
		keys = append(keys, sshagent.Key{ID: "key-" + string(rune('a'+index)), VaultID: "personal", Title: "Signing", PrivateKeyPEM: material.PrivateKeyPEM})
	}
	approver := &recordingApprover{isApproving: true}
	server := sshagent.NewServer(&fakeKeySource{keys: keys}, approver, fakePeerResolver{})
	if signer != nil {
		server.SetSecurityKeySigner(signer)
	}
	socketPath := filepath.Join(createShortTempDirectory(t), "agent.sock")
	listener, err := localsocket.ListenUnixSocket(socketPath)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	serveResult := make(chan error, 1)
	go func() { serveResult <- server.Serve(ctx, listener) }()
	t.Cleanup(func() {
		cancel()
		select {
		case <-serveResult:
		case <-time.After(5 * time.Second):
			t.Error("the agent did not stop")
		}
	})
	t.Setenv(agentSocketEnvironment, socketPath)
	return approver
}

// createShortTempDirectory keeps socket paths under the 104 bytes macOS allows.
func createShortTempDirectory(t *testing.T) string {
	t.Helper()
	directory, err := os.MkdirTemp("", "hss")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(directory) })
	return directory
}

func generateKey(t *testing.T, keyType string) *sshkey.KeyMaterial {
	t.Helper()
	var material *sshkey.KeyMaterial
	var err error
	switch keyType {
	case "ed25519":
		material, err = sshkey.GenerateEd25519Key("signing")
	case "rsa":
		material, err = sshkey.GenerateRSAKey(0, "signing")
	default:
		t.Fatalf("unknown key type %s", keyType)
	}
	if err != nil {
		t.Fatal(err)
	}
	return material
}

func writeFile(t *testing.T, path, content string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

type runResult struct {
	exitCode int
	stdout   string
	stderr   string
}

func runProgram(stdin string, arguments ...string) runResult {
	var stdout, stderr bytes.Buffer
	exitCode := run(arguments, strings.NewReader(stdin), &stdout, &stderr)
	return runResult{exitCode: exitCode, stdout: stdout.String(), stderr: stderr.String()}
}

// requireProgram finds a program the tests check against; CI has OpenSSH and git, so a missing one fails.
func requireProgram(t *testing.T, name string) string {
	t.Helper()
	path, err := exec.LookPath(name)
	if err != nil {
		t.Fatalf("%s is not on PATH: %v", name, err)
	}
	return path
}

// verifyWithSSHKeygen checks signature over message as git does: ssh-keygen -Y verify against an allowed signers file.
func verifyWithSSHKeygen(t *testing.T, authorizedKey, namespace, message, signaturePath string) {
	t.Helper()
	directory := t.TempDir()
	allowedSigners := writeFile(t, filepath.Join(directory, "allowed_signers"), "developer@example.com "+strings.TrimSpace(authorizedKey)+"\n")
	command := exec.Command(requireProgram(t, "ssh-keygen"), "-Y", "verify", "-f", allowedSigners, "-I", "developer@example.com", "-n", namespace, "-s", signaturePath)
	command.Stdin = strings.NewReader(message)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("ssh-keygen -Y verify: %v\n%s", err, output)
	}
}
