package app

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tryhisar/hisar/core/apitypes"
	"github.com/tryhisar/hisar/core/cliprotocol"
	"github.com/tryhisar/hisar/core/item"
	"github.com/tryhisar/hisar/core/sshcert"
	"github.com/tryhisar/hisar/core/sshkey"
	"golang.org/x/crypto/ssh"
)

// A key in a shared vault becomes the team's certificate authority; a member who may edit that vault issues an 8-hour
// certificate for their own key, which is saved on the key, shown with its authority and offered by the SSH agent.
func TestIssueSSHCertificateInTheApp(t *testing.T) {
	test := createUnlockedTestService(t)
	service := test.service
	authorityKey, err := service.GenerateSSHKey(test.familyID, "Prod CA", "")
	if err != nil {
		t.Fatal(err)
	}
	authority, err := service.SetSSHCertificateAuthority(test.familyID, authorityKey.ID, SSHCertificatePolicy{DefaultPrincipals: []string{"alper"}, AllowedPrincipals: []string{"deploy"}})
	if err != nil {
		t.Fatal(err)
	}
	if authority.CertificateAuthority == nil || len(authority.Fields) != 0 {
		t.Fatalf("authority detail = %+v", authority)
	}
	policy := authority.CertificateAuthority.Policy
	if !slices.Equal(policy.DefaultPrincipals, []string{"alper"}) || policy.DefaultValiditySeconds != 8*3600 || policy.MaximumValiditySeconds != 24*3600 ||
		!slices.Equal(policy.Extensions, sshcert.ListDefaultExtensions()) {
		t.Errorf("policy = %+v", policy)
	}
	wantLine := strings.TrimSuffix(authorityKey.PublicKey, " Prod CA") + " Prod CA"
	if authority.CertificateAuthority.TrustedUserCAKeysLine != wantLine || authority.CertificateAuthority.KnownHostsLine != "@cert-authority * "+wantLine {
		t.Errorf("trust lines %q, %q", authority.CertificateAuthority.TrustedUserCAKeysLine, authority.CertificateAuthority.KnownHostsLine)
	}

	laptop, err := service.GenerateSSHKey(test.personalID, "laptop", "")
	if err != nil {
		t.Fatal(err)
	}
	issued, err := service.IssueSSHCertificate(SSHCertificateIssue{AuthorityVaultID: test.familyID, AuthorityItemID: authorityKey.ID, KeyVaultID: test.personalID, KeyItemID: laptop.ID, Principals: []string{"deploy"}})
	if err != nil {
		t.Fatal(err)
	}
	if !issued.IsSaved || len(issued.Key.SSHCertificates) != 1 || len(issued.Key.Fields) != 0 {
		t.Fatalf("issued = %+v", issued)
	}
	certificate := issued.Key.SSHCertificates[0]
	if certificate.AuthorityTitle != "Prod CA" || !slices.Equal(certificate.Principals, []string{"deploy"}) || certificate.KeyFingerprint != laptop.Fingerprint ||
		certificate.AuthorityFingerprint != authorityKey.Fingerprint || !strings.Contains(certificate.KeyID, "(laptop)") {
		t.Errorf("certificate = %+v", certificate)
	}
	validAfter, _ := time.Parse(time.RFC3339, certificate.ValidAfter)
	validBefore, _ := time.Parse(time.RFC3339, certificate.ValidBefore)
	if validBefore.Sub(validAfter) != 8*time.Hour+sshcert.ValidAfterSkew {
		t.Errorf("validity %s to %s", certificate.ValidAfter, certificate.ValidBefore)
	}
	stored := getCachedItem(t, service, test.personalID, laptop.ID)
	if texts := item.ListSSHCertificates(&stored); len(texts) != 1 || texts[0] != certificate.Text {
		t.Errorf("stored certificates %q", texts)
	}

	keys, err := NewSSHKeySource(service).ListKeys(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range keys {
		if key.ID == laptop.ID && !slices.Equal(key.Certificates, []string{certificate.Text}) {
			t.Errorf("the agent's key has certificates %q", key.Certificates)
		}
	}

	authorities, err := service.ListSSHCertificateAuthority()
	if err != nil {
		t.Fatal(err)
	}
	if len(authorities) != 1 || authorities[0].ItemID != authorityKey.ID || !authorities[0].CanIssue || authorities[0].VaultID != test.familyID {
		t.Errorf("authorities = %+v", authorities)
	}

	for name, issue := range map[string]SSHCertificateIssue{
		"principal the policy refuses": {AuthorityVaultID: test.familyID, AuthorityItemID: authorityKey.ID, KeyVaultID: test.personalID, KeyItemID: laptop.ID, Principals: []string{"root"}},
		"longer than the maximum":      {AuthorityVaultID: test.familyID, AuthorityItemID: authorityKey.ID, KeyVaultID: test.personalID, KeyItemID: laptop.ID, ValiditySeconds: 48 * 3600},
		"a key that is no authority":   {AuthorityVaultID: test.personalID, AuthorityItemID: laptop.ID, KeyVaultID: test.personalID, KeyItemID: laptop.ID},
	} {
		if _, err := service.IssueSSHCertificate(issue); err == nil {
			t.Errorf("%s: issued", name)
		}
	}

	// A reader of the authority's vault could decrypt its key, but the apps let only editors issue.
	service.mutex.Lock()
	service.vaultsByID[test.familyID].Role = apitypes.VaultReader
	service.mutex.Unlock()
	if _, err := service.IssueSSHCertificate(SSHCertificateIssue{AuthorityVaultID: test.familyID, AuthorityItemID: authorityKey.ID, KeyVaultID: test.personalID, KeyItemID: laptop.ID}); err == nil ||
		!strings.Contains(err.Error(), "only members who may edit") {
		t.Errorf("a reader issued: %v", err)
	}
	if _, err := service.RemoveSSHCertificateAuthority(test.familyID, authorityKey.ID); err == nil {
		t.Error("a reader removed the authority")
	}
	service.mutex.Lock()
	service.vaultsByID[test.familyID].Role = apitypes.VaultOwner
	service.mutex.Unlock()

	plain, err := service.RemoveSSHCertificateAuthority(test.familyID, authorityKey.ID)
	if err != nil {
		t.Fatal(err)
	}
	if plain.CertificateAuthority != nil {
		t.Error("the key is still an authority")
	}
	if detail, err := service.GetItem(test.personalID, laptop.ID); err != nil || len(detail.SSHCertificates) != 1 {
		t.Errorf("the issued certificate went away with the authority: %v", err)
	}
}

// Editing an SSH key keeps its policy and certificates, which are custom fields the editor does not show.
func TestEditingAnAuthorityKeepsItsPolicyAndCertificates(t *testing.T) {
	test := createUnlockedTestService(t)
	service := test.service
	key, err := service.GenerateSSHKey(test.personalID, "CA", "")
	if err != nil {
		t.Fatal(err)
	}
	authority, err := service.SetSSHCertificateAuthority(test.personalID, key.ID, SSHCertificatePolicy{DefaultPrincipals: []string{"alper"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.IssueSSHCertificate(SSHCertificateIssue{AuthorityVaultID: test.personalID, AuthorityItemID: key.ID, KeyVaultID: test.personalID, KeyItemID: key.ID}); err != nil {
		t.Fatal(err)
	}
	authority, err = service.GetItem(test.personalID, key.ID)
	if err != nil {
		t.Fatal(err)
	}
	authority.Title, authority.Notes = "Prod CA", "rotated yearly"
	saved, err := service.SaveItem(test.personalID, authority)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Title != "Prod CA" || saved.CertificateAuthority == nil || len(saved.SSHCertificates) != 1 {
		t.Errorf("saved = %+v", saved)
	}
}

// hisar ssh: creating an authority, issuing a user certificate (with its own approval each time, even in an approved
// terminal), listing certificates, and issuing a host certificate, all through the app.
func TestCommandLineSSHCertificatesThroughTheApp(t *testing.T) {
	test := createCommandLineTest(t)
	service := test.testService.service
	vaultID := test.testService.personalID
	var hello cliprotocol.HelloResult
	test.mustSend(t, cliprotocol.Request{Type: cliprotocol.TypeHello}, &hello)
	if !hello.HasFeature(cliprotocol.FeatureSSHCertificates) {
		t.Fatalf("hello does not announce SSH certificates: %v", hello.Features)
	}
	var authority cliprotocol.SSHAuthority
	test.mustSend(t, cliprotocol.Request{Type: cliprotocol.TypeCreateSSHAuthority, VaultID: vaultID, Name: "Prod CA",
		SSHAuthority: &cliprotocol.SSHAuthorityChange{Policy: cliprotocol.SSHAuthorityPolicy{DefaultPrincipals: []string{"alper"}, MaximumValiditySeconds: 3600 * 12}}}, &authority)
	if authority.Title != "Prod CA" || !authority.CanIssue || authority.Policy.MaximumValiditySeconds != 12*3600 || !strings.HasPrefix(authority.TrustedUserCAKeysLine, "ssh-ed25519 ") {
		t.Fatalf("authority = %+v", authority)
	}
	if failure := test.send(t, cliprotocol.Request{Type: cliprotocol.TypeCreateSSHAuthority, VaultID: vaultID, Name: "No principals",
		SSHAuthority: &cliprotocol.SSHAuthorityChange{}}, nil); !strings.Contains(failure, "principal") {
		t.Errorf("an authority without principals: %q", failure)
	}
	if items, _ := service.ListItems(vaultID); len(items) != 1 {
		t.Errorf("a refused authority left %d items", len(items))
	}

	key, err := service.GenerateSSHKey(vaultID, "laptop", "")
	if err != nil {
		t.Fatal(err)
	}
	approvalsBefore := test.approver.getCount()
	var issued cliprotocol.SSHCertificate
	issue := cliprotocol.Request{Type: cliprotocol.TypeIssueSSHCertificate, SSHCertificate: &cliprotocol.SSHCertificateChange{
		AuthorityVaultID: vaultID, AuthorityItemID: authority.ItemID, KeyVaultID: vaultID, KeyItemID: key.ID, ValiditySeconds: 3600,
	}}
	test.mustSend(t, issue, &issued)
	test.mustSend(t, issue, &issued)
	if test.approver.getCount() != approvalsBefore+2 {
		t.Errorf("issuing twice asked %d times", test.approver.getCount()-approvalsBefore)
	}
	if !issued.IsSaved || issued.KeyTitle != "laptop" || !slices.Equal(issued.Principals, []string{"alper"}) || issued.AuthorityTitle != "Prod CA" {
		t.Errorf("issued = %+v", issued)
	}
	parsed, err := sshcert.Parse(issued.Text)
	if err != nil || parsed.ValidBefore-parsed.ValidAfter != uint64((time.Hour+sshcert.ValidAfterSkew)/time.Second) {
		t.Errorf("issued certificate %v", err)
	}
	if failure := test.send(t, cliprotocol.Request{Type: cliprotocol.TypeIssueSSHCertificate, SSHCertificate: &cliprotocol.SSHCertificateChange{
		AuthorityVaultID: vaultID, AuthorityItemID: authority.ItemID, KeyVaultID: vaultID, KeyItemID: key.ID, Principals: []string{"root"},
	}}, nil); !strings.Contains(failure, "root") {
		t.Errorf("a principal the policy refuses: %q", failure)
	}

	var listed cliprotocol.SSHCertificateListResult
	test.mustSend(t, cliprotocol.Request{Type: cliprotocol.TypeListSSHCertificate}, &listed)
	if len(listed.Certificates) != 2 || listed.Certificates[0].KeyTitle != "laptop" {
		t.Errorf("listed = %+v", listed)
	}

	hostMaterial, err := sshkey.GenerateEd25519Key("host")
	if err != nil {
		t.Fatal(err)
	}
	var host cliprotocol.SSHCertificate
	test.mustSend(t, cliprotocol.Request{Type: cliprotocol.TypeIssueSSHHostCertificate, SSHCertificate: &cliprotocol.SSHCertificateChange{
		AuthorityVaultID: vaultID, AuthorityItemID: authority.ItemID, HostPublicKey: hostMaterial.AuthorizedKey, HostNames: []string{"build.example.com"},
	}}, &host)
	hostCertificate, err := sshcert.Parse(host.Text)
	if err != nil || hostCertificate.CertType != ssh.HostCert || host.Type != sshcert.TypeHost || !slices.Equal(host.Principals, []string{"build.example.com"}) {
		t.Errorf("host certificate %+v: %v", host, err)
	}
}

// A certificate authority's key is never offered by the SSH agent: through the agent, `ssh-keygen -s` could sign any
// certificate, past the policy and the issue dialog. It is offered again once it stops being an authority.
func TestSSHAgentDoesNotOfferCertificateAuthorityKeys(t *testing.T) {
	test := createUnlockedTestService(t)
	service := test.service
	authorityKey, err := service.GenerateSSHKey(test.familyID, "Prod CA", "")
	if err != nil {
		t.Fatal(err)
	}
	laptop, err := service.GenerateSSHKey(test.personalID, "laptop", "")
	if err != nil {
		t.Fatal(err)
	}
	listAgentKeyIDs := func() []string {
		t.Helper()
		keys, err := NewSSHKeySource(service).ListKeys(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		ids := make([]string, 0, len(keys))
		for _, key := range keys {
			ids = append(ids, key.ID)
		}
		return ids
	}
	if ids := listAgentKeyIDs(); !slices.Contains(ids, authorityKey.ID) || !slices.Contains(ids, laptop.ID) {
		t.Fatalf("before it is an authority, the agent offers %q", ids)
	}

	if _, err := service.SetSSHCertificateAuthority(test.familyID, authorityKey.ID, SSHCertificatePolicy{DefaultPrincipals: []string{"alper"}}); err != nil {
		t.Fatal(err)
	}
	if ids := listAgentKeyIDs(); slices.Contains(ids, authorityKey.ID) || !slices.Contains(ids, laptop.ID) {
		t.Errorf("the agent offers %q while %q is an authority", ids, authorityKey.ID)
	}

	if _, err := service.RemoveSSHCertificateAuthority(test.familyID, authorityKey.ID); err != nil {
		t.Fatal(err)
	}
	if ids := listAgentKeyIDs(); !slices.Contains(ids, authorityKey.ID) {
		t.Errorf("after it stops being an authority, the agent offers %q", ids)
	}
}
