//go:build !windows

package main

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestInjectForceReplacesASymlinkNotItsTarget(t *testing.T) {
	app := startFakeApp(t)
	app.answer = answerSecretRequest
	directory, templatePath := writeTemplate(t, "{{ hisar://Personal/GitHub/password }}")
	targetPath := filepath.Join(directory, "target")
	os.WriteFile(targetPath, []byte("target"), 0o644)
	linkPath := filepath.Join(directory, "link")
	if err := os.Symlink(targetPath, linkPath); err != nil {
		t.Fatal(err)
	}
	if _, _, err := runCapturingOutput(t, false, "", "inject", "-i", templatePath, "-o", linkPath); err == nil {
		t.Error("wrote through a symlink without --force")
	}
	if _, _, err := runCapturingOutput(t, false, "", "inject", "-i", templatePath, "-o", linkPath, "--force"); err != nil {
		t.Fatal(err)
	}
	if content, _ := os.ReadFile(targetPath); string(content) != "target" {
		t.Errorf("the symlink's target changed: %q", content)
	}
	if info, err := os.Lstat(linkPath); err != nil || info.Mode()&os.ModeSymlink != 0 {
		t.Errorf("the symlink stayed: %v", err)
	}
}

func TestWriteFileAtomicallyIsPrivateWhateverTheUmask(t *testing.T) {
	previous := syscall.Umask(0)
	defer syscall.Umask(previous)
	path := filepath.Join(t.TempDir(), "config.yml")
	if err := writeFileAtomically(path, []byte("secret"), false); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("mode %v, %v", info.Mode(), err)
	}
}
