//go:build !linux

package main

import (
	"path/filepath"

	"github.com/tryhisar/hisar/desktop/harness"
)

// Hisar.app keeps the browser host in Contents/MacOS, hisar and hisar-ssh-sign in Contents/Helpers and the omp plugin
// in Contents/Resources.
func getHelperPaths(executableDirectory string) helperPaths {
	return helperPaths{
		browserHost: filepath.Join(executableDirectory, "hisar-browser-host"),
		commandLine: filepath.Join(filepath.Dir(executableDirectory), "Helpers", "hisar"),
		sshSign:     filepath.Join(filepath.Dir(executableDirectory), "Helpers", "hisar-ssh-sign"),
		ompPlugin:   harness.FindOmpPlugin(executableDirectory),
	}
}
