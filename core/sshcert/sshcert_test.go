package sshcert

import (
	"flag"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tryhisar/hisar/core/item"
	"golang.org/x/crypto/ssh"
)

var isUpdating = flag.Bool("update", false, "rewrite the golden certificates in testdata")

// The policy lives in named custom fields of the ssh-key item, so an older app that edits the key keeps it; writing nil
// takes every CA field away and keeps the others.
func TestPolicyRoundTripsThroughItemFields(t *testing.T) {
	authorityItem, _ := createKeyItem(t, "Prod CA", "ed25519")
	authorityItem.Details.Fields = []item.Field{{Name: "Owner", Value: "platform team"}}
	policy := Policy{
		DefaultPrincipals: []string{"alper", " deploy ", "alper"},
		AllowedPrincipals: []string{"root"},
		DefaultValidity:   4 * time.Hour,
		MaximumValidity:   7 * 24 * time.Hour,
		Extensions:        []string{ExtensionUserRC, ExtensionPTY},
		ForceCommand:      " /usr/bin/backup ",
		SourceAddresses:   []string{"10.0.0.0/8", "192.0.2.7"},
	}
	if err := WritePolicy(authorityItem, &policy); err != nil {
		t.Fatal(err)
	}
	wantFields := []item.Field{
		{Name: item.FieldCertificateAuthority, Value: "yes"},
		{Name: item.FieldCADefaultPrincipals, Value: "alper, deploy"},
		{Name: item.FieldCAAllowedPrincipals, Value: "root"},
		{Name: item.FieldCADefaultValidity, Value: "4h"},
		{Name: item.FieldCAMaximumValidity, Value: "7d"},
		{Name: item.FieldCAExtensions, Value: "permit-pty, permit-user-rc"},
		{Name: item.FieldCAForceCommand, Value: "/usr/bin/backup"},
		{Name: item.FieldCASourceAddresses, Value: "10.0.0.0/8, 192.0.2.7"},
		{Name: "Owner", Value: "platform team"},
	}
	if !slices.Equal(authorityItem.Details.Fields, wantFields) {
		t.Fatalf("fields = %+v", authorityItem.Details.Fields)
	}
	read, err := ReadPolicy(authorityItem)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(read.DefaultPrincipals, []string{"alper", "deploy"}) || !slices.Equal(read.ListAllowedPrincipals(), []string{"alper", "deploy", "root"}) ||
		read.DefaultValidity != 4*time.Hour || read.MaximumValidity != 7*24*time.Hour || read.ForceCommand != "/usr/bin/backup" ||
		!slices.Equal(read.Extensions, []string{ExtensionPTY, ExtensionUserRC}) || !slices.Equal(read.SourceAddresses, []string{"10.0.0.0/8", "192.0.2.7"}) {
		t.Errorf("read policy = %+v", read)
	}
	if err := WritePolicy(authorityItem, nil); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(authorityItem.Details.Fields, []item.Field{{Name: "Owner", Value: "platform team"}}) {
		t.Errorf("after removing the authority: %+v", authorityItem.Details.Fields)
	}
	if _, err := ReadPolicy(authorityItem); err != ErrNotAuthority {
		t.Errorf("ReadPolicy of a plain key = %v", err)
	}
	login := &item.Item{Overview: item.Overview{Title: "Login"}}
	if err := WritePolicy(login, &policy); err == nil {
		t.Error("a login became a certificate authority")
	}
}

func TestPolicyRefusesWhatOpenSSHWouldMisread(t *testing.T) {
	for name, policy := range map[string]Policy{
		"no principal":             {},
		"principal with a space":   {DefaultPrincipals: []string{"al per"}},
		"principal with a comma":   {DefaultPrincipals: []string{"a,b"}},
		"unknown extension":        {DefaultPrincipals: []string{"a"}, Extensions: []string{"permit-everything"}},
		"too long":                 {DefaultPrincipals: []string{"a"}, MaximumValidity: 60 * 24 * time.Hour},
		"default over the maximum": {DefaultPrincipals: []string{"a"}, DefaultValidity: 2 * time.Hour, MaximumValidity: time.Hour},
		"bad source address":       {DefaultPrincipals: []string{"a"}, SourceAddresses: []string{"example.com"}},
		"two-line command":         {DefaultPrincipals: []string{"a"}, ForceCommand: "ls\nrm -rf /"},
	} {
		if _, err := policy.Normalize(); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestResolveUserRequestAppliesThePolicy(t *testing.T) {
	policy := NewPolicy([]string{"alper"})
	policy.AllowedPrincipals = []string{"deploy"}
	policy.SourceAddresses = []string{"10.0.0.0/8"}
	resolved, err := ResolveUserRequest(policy, UserRequest{KeyID: "alper@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(resolved.Principals, []string{"alper"}) || resolved.Validity != 8*time.Hour ||
		!slices.Equal(resolved.Extensions, []string{ExtensionPTY, ExtensionPortForwarding, ExtensionUserRC}) ||
		!slices.Equal(resolved.SourceAddresses, []string{"10.0.0.0/8"}) {
		t.Errorf("defaults = %+v", resolved)
	}
	resolved, err = ResolveUserRequest(policy, UserRequest{KeyID: "k", Principals: []string{"deploy", "alper"}, Validity: time.Hour, Extensions: []string{}, ForceCommand: "uptime"})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(resolved.Principals, []string{"deploy", "alper"}) || resolved.Validity != time.Hour || len(resolved.Extensions) != 0 || resolved.ForceCommand != "uptime" {
		t.Errorf("narrowed = %+v", resolved)
	}
	for name, request := range map[string]UserRequest{
		"principal not allowed":       {KeyID: "k", Principals: []string{"root"}},
		"longer than the maximum":     {KeyID: "k", Validity: 25 * time.Hour},
		"extension not granted":       {KeyID: "k", Extensions: []string{ExtensionAgentForwarding}},
		"source address widened":      {KeyID: "k", SourceAddresses: []string{"0.0.0.0/0"}},
		"no key ID":                   {},
		"key ID over two lines":       {KeyID: "a\nb"},
		"shorter than a minute":       {KeyID: "k", Validity: time.Second},
		"unknown extension requested": {KeyID: "k", Extensions: []string{"permit-root"}},
	} {
		if _, err := ResolveUserRequest(policy, request); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	policy.ForceCommand = "/usr/bin/backup"
	if _, err := ResolveUserRequest(policy, UserRequest{KeyID: "k", ForceCommand: "bash"}); err == nil {
		t.Error("a request replaced the authority's forced command")
	}
	onlyAllowed := Policy{AllowedPrincipals: []string{"deploy"}}
	if _, err := ResolveUserRequest(onlyAllowed, UserRequest{KeyID: "k"}); err == nil || !strings.Contains(err.Error(), "deploy") {
		t.Errorf("an authority without default principals issued without any: %v", err)
	}
}

// An issued certificate passes x/crypto/ssh's own checks for its principals and validity, and says what was asked.
func TestIssuedCertificateVerifiesWithCertChecker(t *testing.T) {
	for _, keyType := range []string{"ed25519", "rsa"} {
		t.Run(keyType, func(t *testing.T) {
			authorityItem, authority := createKeyItem(t, "Prod CA", keyType)
			if err := WritePolicy(authorityItem, &Policy{DefaultPrincipals: []string{"alper"}, AllowedPrincipals: []string{"deploy"}}); err != nil {
				t.Fatal(err)
			}
			keyItem, _ := createKeyItem(t, "laptop", "ed25519")
			signer, policy, err := ReadAuthoritySigner(authorityItem)
			if err != nil {
				t.Fatal(err)
			}
			publicKey, err := ReadItemPublicKey(keyItem)
			if err != nil {
				t.Fatal(err)
			}
			request := UserRequest{KeyID: BuildKeyID("alper@example.com", "laptop"), Principals: []string{"alper", "deploy"}, ForceCommand: "uptime", SourceAddresses: []string{"127.0.0.1"}}
			certificate, err := IssueUserCertificate(signer, policy, publicKey, request, testNow, nil)
			if err != nil {
				t.Fatal(err)
			}
			wantAlgorithm := ssh.KeyAlgoED25519
			if keyType == "rsa" {
				wantAlgorithm = ssh.KeyAlgoRSASHA512
			}
			if certificate.Signature.Format != wantAlgorithm {
				t.Errorf("signature algorithm %s, want %s", certificate.Signature.Format, wantAlgorithm)
			}
			checker := &ssh.CertChecker{
				IsUserAuthority:          func(key ssh.PublicKey) bool { return string(key.Marshal()) == string(authority.PublicKey().Marshal()) },
				Clock:                    func() time.Time { return testNow },
				SupportedCriticalOptions: []string{OptionForceCommand, OptionSourceAddress},
			}
			if err := checker.CheckCert("deploy", certificate); err != nil {
				t.Errorf("CheckCert: %v", err)
			}
			if err := checker.CheckCert("root", certificate); err == nil {
				t.Error("a principal the certificate does not name passed")
			}
			checker.Clock = func() time.Time { return testNow.Add(8*time.Hour + time.Second) }
			if err := checker.CheckCert("alper", certificate); err == nil {
				t.Error("an expired certificate passed")
			}
			description := Describe(certificate)
			if description.Type != TypeUser || description.KeyID != "alper@example.com (laptop)" || !slices.Equal(description.Principals, []string{"alper", "deploy"}) ||
				!description.ValidAfter.Equal(testNow.Add(-ValidAfterSkew)) || !description.ValidBefore.Equal(testNow.Add(8*time.Hour)) ||
				description.ForceCommand != "uptime" || !slices.Equal(description.SourceAddresses, []string{"127.0.0.1"}) ||
				!slices.Equal(description.Extensions, []string{ExtensionPortForwarding, ExtensionPTY, ExtensionUserRC}) ||
				description.KeyFingerprint != keyItem.Overview.Fingerprint || description.AuthorityFingerprint != authorityItem.Overview.Fingerprint {
				t.Errorf("description = %+v", description)
			}
			parsed, err := Parse(Format(certificate))
			if err != nil || string(parsed.Marshal()) != string(certificate.Marshal()) {
				t.Errorf("Parse(Format) = %v", err)
			}
		})
	}
}

// The golden certificate freezes the wire format: the same CA, key, request, time and randomness give the same bytes.
func TestGoldenUserCertificate(t *testing.T) {
	authority := createSeedSigner(t, 1)
	key := createSeedSigner(t, 2)
	request := UserRequest{KeyID: BuildKeyID("alper@example.com", "laptop"), Principals: []string{"alper", "deploy"}, ForceCommand: "uptime", SourceAddresses: []string{"10.0.0.0/8"}}
	policy := Policy{DefaultPrincipals: []string{"alper"}, AllowedPrincipals: []string{"deploy"}, Extensions: ListExtensions()}
	certificate, err := IssueUserCertificate(authority, policy, key.PublicKey(), request, testNow, &deterministicReader{})
	if err != nil {
		t.Fatal(err)
	}
	host, err := IssueHostCertificate(authority, createSeedSigner(t, 3).PublicKey(), HostRequest{HostNames: []string{"build.example.com", "10.0.0.5"}}, testNow, &deterministicReader{})
	if err != nil {
		t.Fatal(err)
	}
	for name, certificate := range map[string]*ssh.Certificate{"user-certificate.golden": certificate, "host-certificate.golden": host} {
		path := filepath.Join("testdata", name)
		got := Format(certificate) + "\n"
		if *isUpdating {
			if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		want, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if got != string(want) {
			t.Errorf("%s changed:\n got %s\nwant %s", name, got, want)
		}
	}
	// OpenSSH itself reads the golden certificates where ssh-keygen is installed.
	sshKeygen, err := exec.LookPath("ssh-keygen")
	if err != nil {
		return
	}
	for name, wantType := range map[string]string{"user-certificate.golden": "user certificate", "host-certificate.golden": "host certificate"} {
		output, err := exec.Command(sshKeygen, "-L", "-f", filepath.Join("testdata", name)).CombinedOutput()
		if err != nil || !strings.Contains(string(output), wantType) {
			t.Errorf("ssh-keygen -L %s: %v\n%s", name, err, output)
		}
	}
}

// The end-to-end check: a server that trusts only the authority (sshd's TrustedUserCAKeys) lets the key in with its
// certificate as a principal it names, and refuses another user, the plain key and the certificate once it expired.
func TestCertificateSignsInToServerTrustingTheAuthority(t *testing.T) {
	authorityItem, authority := createKeyItem(t, "Prod CA", "ed25519")
	if err := WritePolicy(authorityItem, &Policy{DefaultPrincipals: []string{"deploy"}, DefaultValidity: time.Hour}); err != nil {
		t.Fatal(err)
	}
	keyItem, keySigner := createKeyItem(t, "laptop", "ed25519")
	signer, policy, err := ReadAuthoritySigner(authorityItem)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	certificate, err := IssueUserCertificate(signer, policy, keySigner.PublicKey(), UserRequest{KeyID: "alper@example.com"}, now, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := AddCertificate(keyItem, certificate, now); err != nil {
		t.Fatal(err)
	}
	stored := ListCurrentCertificates(keyItem, now)
	if len(stored) != 1 {
		t.Fatalf("stored certificates: %d", len(stored))
	}
	certificateSigner, err := ssh.NewCertSigner(stored[0], keySigner)
	if err != nil {
		t.Fatal(err)
	}
	clock := now
	address := startSSHServer(t, authority.PublicKey(), func() time.Time { return clock })
	if err := connectSSH(address, "deploy", certificateSigner); err != nil {
		t.Fatalf("certificate login: %v", err)
	}
	if err := connectSSH(address, "root", certificateSigner); err == nil {
		t.Error("the certificate signed in as a principal it does not name")
	}
	if err := connectSSH(address, "deploy", keySigner); err == nil {
		t.Error("the plain key signed in to a server that trusts only the authority")
	}
	clock = now.Add(time.Hour + time.Minute)
	if err := connectSSH(address, "deploy", certificateSigner); err == nil {
		t.Error("an expired certificate signed in")
	}
	otherAuthority := createSeedSigner(t, 7)
	forged, err := IssueUserCertificate(otherAuthority, policy, keySigner.PublicKey(), UserRequest{KeyID: "x"}, now, nil)
	if err != nil {
		t.Fatal(err)
	}
	forgedSigner, _ := ssh.NewCertSigner(forged, keySigner)
	clock = now
	if err := connectSSH(address, "deploy", forgedSigner); err == nil {
		t.Error("a certificate from another authority signed in")
	}
}

func TestHostCertificateAndKnownHostsLine(t *testing.T) {
	authority := createSeedSigner(t, 1)
	hostKey := createSeedSigner(t, 3)
	certificate, err := IssueHostCertificate(authority, hostKey.PublicKey(), HostRequest{HostNames: []string{"build.example.com"}}, testNow, nil)
	if err != nil {
		t.Fatal(err)
	}
	checker := &ssh.CertChecker{
		IsHostAuthority: func(key ssh.PublicKey, address string) bool {
			return string(key.Marshal()) == string(authority.PublicKey().Marshal())
		},
		Clock: func() time.Time { return testNow.Add(300 * 24 * time.Hour) },
	}
	address := &net.TCPAddr{IP: net.IPv4(192, 0, 2, 1), Port: 22}
	if err := checker.CheckHostKey("build.example.com:22", address, certificate); err != nil {
		t.Errorf("CheckHostKey: %v", err)
	}
	if err := checker.CheckHostKey("other.example.com:22", address, certificate); err == nil {
		t.Error("the host certificate passed for another host")
	}
	if Describe(certificate).Type != TypeHost || certificate.KeyId != "build.example.com" {
		t.Errorf("host certificate %+v", Describe(certificate))
	}
	if _, err := IssueHostCertificate(authority, certificate, HostRequest{HostNames: []string{"a"}}, testNow, nil); err == nil {
		t.Error("a certificate was certified as a host key")
	}
	if _, err := IssueHostCertificate(authority, hostKey.PublicKey(), HostRequest{}, testNow, nil); err == nil {
		t.Error("a host certificate without host names was issued")
	}
	line := CertAuthorityLine(authority.PublicKey(), "*.example.com", "Prod CA")
	wantPrefix := "@cert-authority *.example.com ssh-ed25519 "
	if !strings.HasPrefix(line, wantPrefix) || !strings.HasSuffix(line, " Prod CA") {
		t.Errorf("known_hosts line %q", line)
	}
	if trusted := TrustedUserCAKeysLine(authority.PublicKey(), "Prod CA"); !strings.HasPrefix(trusted, "ssh-ed25519 ") || !strings.HasSuffix(trusted, " Prod CA") {
		t.Errorf("TrustedUserCAKeys line %q", trusted)
	}
	if line := CertAuthorityLine(authority.PublicKey(), "", ""); !strings.HasPrefix(line, "@cert-authority * ssh-ed25519 ") {
		t.Errorf("known_hosts line for every host %q", line)
	}
}

// A key item keeps its current certificates only, at most MaximumStoredCertificates, newest last; a certificate for
// another key is refused.
func TestAddCertificateKeepsCurrentOnes(t *testing.T) {
	authority := createSeedSigner(t, 1)
	keyItem, keySigner := createKeyItem(t, "laptop", "ed25519")
	policy := NewPolicy([]string{"alper"})
	policy.MaximumValidity = 31 * 24 * time.Hour
	issue := func(at time.Time, validity time.Duration) *ssh.Certificate {
		certificate, err := IssueUserCertificate(authority, policy, keySigner.PublicKey(), UserRequest{KeyID: "k", Validity: validity}, at, nil)
		if err != nil {
			t.Fatal(err)
		}
		return certificate
	}
	expiring := issue(testNow, time.Hour)
	if err := AddCertificate(keyItem, expiring, testNow); err != nil {
		t.Fatal(err)
	}
	later := testNow.Add(2 * time.Hour)
	for index := range MaximumStoredCertificates + 2 {
		if err := AddCertificate(keyItem, issue(later.Add(time.Duration(index)*time.Minute), 24*time.Hour), later.Add(time.Duration(index)*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	stored := item.ListSSHCertificates(keyItem)
	if len(stored) != MaximumStoredCertificates {
		t.Fatalf("stored %d certificates", len(stored))
	}
	if slices.Contains(stored, Format(expiring)) {
		t.Error("an expired certificate was kept")
	}
	current := ListCurrentCertificates(keyItem, later.Add(20*time.Minute))
	if len(current) != MaximumStoredCertificates || current[0].ValidAfter < current[len(current)-1].ValidAfter {
		t.Errorf("current certificates are not newest first")
	}
	otherItem, _ := createKeyItem(t, "other", "ed25519")
	if err := AddCertificate(otherItem, expiring, testNow); err == nil {
		t.Error("a certificate was stored on another key")
	}
}

func TestValidityTextRoundTrips(t *testing.T) {
	for text, want := range map[string]time.Duration{"30m": 30 * time.Minute, "8h": 8 * time.Hour, "7d": 7 * 24 * time.Hour, "2w": 14 * 24 * time.Hour, "1h30m": 90 * time.Minute} {
		if got, err := ParseValidity(text); err != nil || got != want {
			t.Errorf("ParseValidity(%q) = %v, %v", text, got, err)
		}
	}
	for _, text := range []string{"", "0h", "-1h", "8 hours", "xd"} {
		if _, err := ParseValidity(text); err == nil {
			t.Errorf("ParseValidity(%q) accepted", text)
		}
	}
	for validity, want := range map[time.Duration]string{time.Minute: "1 minute", 30 * time.Minute: "30 minutes", time.Hour: "1 hour", 8 * time.Hour: "8 hours",
		90 * time.Minute: "1 hour 30 minutes", 24 * time.Hour: "1 day", 7 * 24 * time.Hour: "7 days", 36 * time.Hour: "36 hours"} {
		if got := FormatValidity(validity); got != want {
			t.Errorf("FormatValidity(%v) = %q, want %q", validity, got, want)
		}
	}
}
