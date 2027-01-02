package main

import (
	"flag"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/tryhisar/hisar/core/cliprotocol"
)

func TestSelectSSHAuthority(t *testing.T) {
	authorities := []cliprotocol.SSHAuthority{
		{VaultID: "v1", VaultName: "Personal", ItemID: "i1", Title: "Prod CA"},
		{VaultID: "v2", VaultName: "Platform", ItemID: "i2", Title: "Prod CA"},
		{VaultID: "v2", VaultName: "Platform", ItemID: "i3", Title: "Staging CA"},
	}
	if authority, err := selectSSHAuthority(authorities, "staging ca", ""); err != nil || authority.ItemID != "i3" {
		t.Errorf("by title: %+v, %v", authority, err)
	}
	if authority, err := selectSSHAuthority(authorities, "i2", ""); err != nil || authority.ItemID != "i2" {
		t.Errorf("by ID: %+v, %v", authority, err)
	}
	if _, err := selectSSHAuthority(authorities, "Prod CA", ""); err == nil || !strings.Contains(err.Error(), "2 certificate authorities") {
		t.Errorf("an ambiguous title: %v", err)
	}
	if authority, err := selectSSHAuthority(authorities, "Prod CA", "platform"); err != nil || authority.ItemID != "i2" {
		t.Errorf("in a vault: %+v, %v", authority, err)
	}
	if _, err := selectSSHAuthority(authorities, "Dev CA", ""); err == nil {
		t.Error("found an authority that does not exist")
	}
}

// Only the flags given change a policy, so hisar ssh ca set --valid 4h keeps the principals.
func TestPolicyFlagsChangeOnlyWhatIsGiven(t *testing.T) {
	flags := flag.NewFlagSet("ssh", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	policyFlags := addPolicyFlags(flags)
	if _, err := parse(flags, []string{"--valid", "4h", "--allow", "deploy", "--allow", "root", "--no-extensions"}); err != nil {
		t.Fatal(err)
	}
	policy := cliprotocol.SSHAuthorityPolicy{DefaultPrincipals: []string{"alper"}, MaximumValiditySeconds: 86400, ForceCommand: "uptime"}
	if err := policyFlags.apply(flags, &policy); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(policy.DefaultPrincipals, []string{"alper"}) || !slices.Equal(policy.AllowedPrincipals, []string{"deploy", "root"}) ||
		policy.DefaultValiditySeconds != 4*3600 || policy.MaximumValiditySeconds != 86400 || policy.Extensions == nil || len(policy.Extensions) != 0 || policy.ForceCommand != "uptime" {
		t.Errorf("policy = %+v", policy)
	}

	flags = flag.NewFlagSet("ssh", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	policyFlags = addPolicyFlags(flags)
	if _, err := parse(flags, []string{"--valid", "eight hours"}); err != nil {
		t.Fatal(err)
	}
	if err := policyFlags.apply(flags, &policy); err == nil {
		t.Error("an unreadable validity was accepted")
	}
}
