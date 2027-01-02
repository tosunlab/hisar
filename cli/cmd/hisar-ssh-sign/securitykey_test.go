package main

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/tryhisar/hisar/core/sshagent"
	"github.com/tryhisar/hisar/core/sshkey"
	"github.com/tryhisar/hisar/core/sshkey/sshkeytest"
	"golang.org/x/crypto/ssh"
)

// deviceSigner signs security key SSH keys with a software security key, as the desktop app's signer does after the
// touch.
type deviceSigner struct{ device *sshkeytest.SecurityKey }

func (signer deviceSigner) SignWithSecurityKey(_ context.Context, request sshagent.SecurityKeySignRequest) (*ssh.Signature, error) {
	return signer.device.Sign(request.Key, request.Data, false)
}

// TestSignWithSecurityKeySSHKeySSHKeygenVerifies: git commit signing through the agent works with sk keys, and OpenSSH's
// own ssh-keygen -Y verify accepts the signature.
func TestSignWithSecurityKeySSHKeySSHKeygenVerifies(t *testing.T) {
	device := sshkeytest.New()
	for _, keyType := range []string{ssh.KeyAlgoSKED25519, ssh.KeyAlgoSKECDSA256} {
		t.Run(keyType, func(t *testing.T) {
			securityKey, err := device.Create(keyType, sshkey.DefaultSecurityKeyApplication, sshkey.SecurityKeyFlagUserPresenceRequired)
			if err != nil {
				t.Fatal(err)
			}
			material, err := sshkey.BuildSecurityKeyMaterial(securityKey, "YubiKey")
			if err != nil {
				t.Fatal(err)
			}
			approver := startHisarAgentSigning(t, deviceSigner{device: device}, material)
			directory := t.TempDir()
			keyPath := writeFile(t, filepath.Join(directory, "signing.pub"), material.AuthorizedKey)
			messagePath := writeFile(t, filepath.Join(directory, ".git_signing_buffer_tmp"), testCommit)
			result := runProgram("", "-Y", "sign", "-n", "git", "-f", keyPath, messagePath)
			if result.exitCode != 0 {
				t.Fatalf("exit %d: %s", result.exitCode, result.stderr)
			}
			verifyWithSSHKeygen(t, material.AuthorizedKey, "git", testCommit, messagePath+".sig")
			if requests := approver.listRequests(); len(requests) != 1 || !requests[0].IsSecurityKey {
				t.Fatalf("approval requests: %+v", requests)
			}
		})
	}
}
