package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/tryhisar/hisar/core/sshagent"
)

const testCommit = "tree 4b825dc642cb6eb9a060e54bf8d69288fbee4904\nauthor Developer <developer@example.com> 1767000000 +0000\ncommitter Developer <developer@example.com> 1767000000 +0000\n\nAdd the signing helper\n"

func TestSignWritesSignatureSSHKeygenVerifies(t *testing.T) {
	for _, keyType := range []string{"ed25519", "rsa"} {
		t.Run(keyType, func(t *testing.T) {
			material := generateKey(t, keyType)
			approver := startHisarAgent(t, material)
			directory := t.TempDir()
			keyPath := writeFile(t, filepath.Join(directory, "signing.pub"), material.AuthorizedKey)
			messagePath := writeFile(t, filepath.Join(directory, ".git_signing_buffer_tmp"), testCommit)

			result := runProgram("", "-Y", "sign", "-n", "git", "-f", keyPath, messagePath)
			if result.exitCode != 0 {
				t.Fatalf("exit %d: %s", result.exitCode, result.stderr)
			}
			verifyWithSSHKeygen(t, material.AuthorizedKey, "git", testCommit, messagePath+".sig")
			requests := approver.listRequests()
			if len(requests) != 1 || requests[0].SignatureNamespace != sshagent.GitSignatureNamespace || requests[0].KeyID != "key-a" {
				t.Fatalf("approval requests: %+v", requests)
			}
		})
	}
}

func TestSignLiteralKeyFromStandardInput(t *testing.T) {
	material := generateKey(t, "ed25519")
	startHisarAgent(t, material)
	directory := t.TempDir()
	// git writes a literal user.signingkey (key::ssh-ed25519 …) to a file and adds -U.
	keyPath := writeFile(t, filepath.Join(directory, ".git_signing_key_tmp"), material.AuthorizedKey)

	result := runProgram("a tag message\n", "-Y", "sign", "-n", "file", "-O", "hashalg=sha256", "-U", "-f", keyPath, "-")
	if result.exitCode != 0 {
		t.Fatalf("exit %d: %s", result.exitCode, result.stderr)
	}
	if !strings.HasPrefix(result.stdout, armorStart+"\n") || !strings.HasSuffix(result.stdout, armorEnd+"\n") {
		t.Fatalf("not an armored signature:\n%s", result.stdout)
	}
	signaturePath := writeFile(t, filepath.Join(directory, "message.sig"), result.stdout)
	verifyWithSSHKeygen(t, material.AuthorizedKey, "file", "a tag message\n", signaturePath)
}

func TestSignFindsPublicKeyBesidePrivateKeyPath(t *testing.T) {
	material := generateKey(t, "ed25519")
	startHisarAgent(t, material)
	directory := t.TempDir()
	keyPath := filepath.Join(directory, "id_ed25519")
	writeFile(t, keyPath, "a private key Hisar keeps elsewhere\n")
	writeFile(t, keyPath+".pub", material.AuthorizedKey)
	messagePath := writeFile(t, filepath.Join(directory, "message"), testCommit)

	if result := runProgram("", "-Ysign", "-ngit", "-f", keyPath, messagePath); result.exitCode != 0 {
		t.Fatalf("exit %d: %s", result.exitCode, result.stderr)
	}
	verifyWithSSHKeygen(t, material.AuthorizedKey, "git", testCommit, messagePath+".sig")
}

func TestSignFailures(t *testing.T) {
	material := generateKey(t, "ed25519")
	otherMaterial := generateKey(t, "ed25519")
	for _, test := range []struct {
		name         string
		isApproving  bool
		isAgentDown  bool
		keyContent   string
		arguments    []string
		hasSignature bool
		wantError    string
	}{
		{name: "denied", keyContent: material.AuthorizedKey, wantError: "Hisar did not sign with " + material.Fingerprint},
		{name: "key not in Hisar", isApproving: true, keyContent: otherMaterial.AuthorizedKey, wantError: "Hisar did not sign with " + otherMaterial.Fingerprint},
		{name: "Hisar not running", isApproving: true, isAgentDown: true, keyContent: material.AuthorizedKey, wantError: errAppNotRunning.Error()},
		{name: "not a key", isApproving: true, keyContent: "user.signingkey\n", wantError: "is not an SSH public key"},
		{name: "signature exists", isApproving: true, keyContent: material.AuthorizedKey, hasSignature: true, wantError: ".sig already exists"},
		{name: "no namespace", isApproving: true, keyContent: material.AuthorizedKey, arguments: []string{"-Y", "sign", "-f"}, wantError: "missing the namespace"},
		{name: "unknown option", isApproving: true, keyContent: material.AuthorizedKey, arguments: []string{"-Y", "sign", "-n", "git", "-t", "ed25519", "-f"}, wantError: "unsupported option -t"},
		{name: "unknown hash", isApproving: true, keyContent: material.AuthorizedKey, arguments: []string{"-Y", "sign", "-n", "git", "-O", "hashalg=md5", "-f"}, wantError: `unsupported hash algorithm "md5"`},
	} {
		t.Run(test.name, func(t *testing.T) {
			approver := startHisarAgent(t, material)
			approver.setApproving(test.isApproving)
			if test.isAgentDown {
				t.Setenv(agentSocketEnvironment, filepath.Join(t.TempDir(), "missing.sock"))
			}
			directory := t.TempDir()
			keyPath := writeFile(t, filepath.Join(directory, "signing.pub"), test.keyContent)
			messagePath := writeFile(t, filepath.Join(directory, "message"), testCommit)
			if test.hasSignature {
				writeFile(t, messagePath+".sig", "an earlier signature")
			}
			arguments := test.arguments
			if arguments == nil {
				arguments = []string{"-Y", "sign", "-n", "git", "-f"}
			}
			result := runProgram("", append(arguments, keyPath, messagePath)...)
			if result.exitCode != exitFailure || !strings.Contains(result.stderr, test.wantError) || !strings.HasPrefix(result.stderr, programName+": ") {
				t.Fatalf("exit %d, stderr %q, want %q", result.exitCode, result.stderr, test.wantError)
			}
			if content, _ := os.ReadFile(messagePath + ".sig"); test.hasSignature != (content != nil) || (test.hasSignature && string(content) != "an earlier signature") {
				t.Fatalf("signature file: %q", content)
			}
		})
	}
}

func TestRunPassesOtherCommandsToSSHKeygen(t *testing.T) {
	requireProgram(t, "ssh-keygen")
	material := generateKey(t, "ed25519")
	keyPath := writeFile(t, filepath.Join(t.TempDir(), "signing.pub"), material.AuthorizedKey)

	result := runProgram("", "-l", "-f", keyPath)
	if result.exitCode != 0 || !strings.Contains(result.stdout, material.Fingerprint) {
		t.Fatalf("exit %d, stdout %q, stderr %q", result.exitCode, result.stdout, result.stderr)
	}
	// check-novalidate of a signature that is not there fails in ssh-keygen, with its exit code.
	result = runProgram(testCommit, "-Y", "check-novalidate", "-n", "git", "-s", filepath.Join(t.TempDir(), "missing.sig"))
	if result.exitCode == 0 || result.stderr == "" {
		t.Fatalf("exit %d, stderr %q", result.exitCode, result.stderr)
	}
}

func TestParseOptions(t *testing.T) {
	for _, test := range []struct {
		arguments    []string
		wantOptions  []option
		wantOperands []string
	}{
		{[]string{"-Y", "sign", "-n", "git", "-f", "key", "-U", "buffer"}, []option{{'Y', "sign"}, {'n', "git"}, {'f', "key"}, {letter: 'U'}}, []string{"buffer"}},
		{[]string{"-qUYsign", "-ngit", "-fkey", "--", "-buffer"}, []option{{letter: 'q'}, {letter: 'U'}, {'Y', "sign"}, {'n', "git"}, {'f', "key"}}, []string{"-buffer"}},
		{[]string{"-Y", "sign", "-", "-f", "key"}, []option{{'Y', "sign"}}, []string{"-", "-f", "key"}},
		{[]string{"-Y", "verify", "-s", "sig", "-I", "principal"}, []option{{'Y', "verify"}, {'s', "sig"}, {'I', "principal"}}, nil},
	} {
		options, operands, err := parseOptions(test.arguments)
		if err != nil || !reflect.DeepEqual(options, test.wantOptions) || !reflect.DeepEqual(operands, test.wantOperands) {
			t.Errorf("parseOptions(%q) = %v, %q, %v", test.arguments, options, operands, err)
		}
	}
	if _, _, err := parseOptions([]string{"-Y", "sign", "-n"}); err == nil {
		t.Error("parseOptions accepted -n without a value")
	}
}

// TestGitSignsAndVerifiesCommit runs git with hisar-ssh-sign as gpg.ssh.program, for signing and then for verifying.
func TestGitSignsAndVerifiesCommit(t *testing.T) {
	gitPath := requireProgram(t, "git")
	requireProgram(t, "ssh-keygen")
	material := generateKey(t, "ed25519")
	approver := startHisarAgent(t, material)
	executablePath, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(runAsProgramEnvironment, "1")
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(home, "gitconfig"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	// Signing must not depend on SSH_AUTH_SOCK, which git's ssh-keygen would need for an agent.
	t.Setenv("SSH_AUTH_SOCK", "")
	repositoryPath := t.TempDir()
	allowedSigners := writeFile(t, filepath.Join(home, "allowed_signers"), "developer@example.com "+strings.TrimSpace(material.AuthorizedKey)+"\n")
	runGit := func(arguments ...string) string {
		t.Helper()
		command := exec.Command(gitPath, append([]string{"-C", repositoryPath}, arguments...)...)
		output, err := command.CombinedOutput()
		if err != nil {
			t.Fatalf("git %s: %v\n%s", strings.Join(arguments, " "), err, output)
		}
		return string(output)
	}
	runGit("init", "-q")
	for _, setting := range [][2]string{
		{"user.name", "Developer"}, {"user.email", "developer@example.com"}, {"gpg.format", "ssh"},
		{"gpg.ssh.program", executablePath}, {"user.signingkey", "key::" + strings.TrimSpace(material.AuthorizedKey)},
		{"gpg.ssh.allowedSignersFile", allowedSigners}, {"commit.gpgsign", "true"},
	} {
		runGit("config", setting[0], setting[1])
	}
	runGit("commit", "-q", "--allow-empty", "-m", "Add the signing helper")
	if output := runGit("verify-commit", "-v", "HEAD"); !strings.Contains(output, `Good "git" signature for developer@example.com`) {
		t.Fatalf("git verify-commit:\n%s", output)
	}
	if requests := approver.listRequests(); len(requests) != 1 || requests[0].SignatureNamespace != sshagent.GitSignatureNamespace {
		t.Fatalf("approval requests: %+v", requests)
	}
}
