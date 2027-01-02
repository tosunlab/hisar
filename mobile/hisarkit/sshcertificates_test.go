package hisarkit

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/tryhisar/hisar/core/app"
	"github.com/tryhisar/hisar/core/app/apptest"
)

// The iPhone's certificate screens: making a key an authority, listing it, issuing a certificate for another key and
// stopping, all as JSON.
func TestSSHCertificatesAsJSON(t *testing.T) {
	fixture := apptest.NewUnlocked(t)
	hisar := &Hisar{service: fixture.Service}
	authorityKey, err := fixture.Service.GenerateSSHKey(fixture.FamilyVaultID, "Prod CA", "")
	if err != nil {
		t.Fatal(err)
	}
	laptop, err := fixture.Service.GenerateSSHKey(fixture.PersonalVaultID, "laptop", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := hisar.SetSSHCertificateAuthority(fixture.FamilyVaultID, authorityKey.ID, "not json"); err == nil {
		t.Error("a broken policy was accepted")
	}
	if _, err := hisar.SetSSHCertificateAuthority(fixture.FamilyVaultID, authorityKey.ID, `{"defaultPrincipals":[]}`); err == nil || !strings.Contains(err.Error(), "principal") {
		t.Errorf("a policy without principals: %v", err)
	}
	authority := decodeJSON[app.ItemDetail](t)(hisar.SetSSHCertificateAuthority(fixture.FamilyVaultID, authorityKey.ID,
		`{"defaultPrincipals":["alper"],"allowedPrincipals":["deploy"],"defaultValiditySeconds":3600,"maximumValiditySeconds":14400,"extensions":["permit-pty"]}`))
	if authority.CertificateAuthority == nil || authority.CertificateAuthority.Policy.DefaultValiditySeconds != 3600 ||
		!strings.HasPrefix(authority.CertificateAuthority.KnownHostsLine, "@cert-authority * ") {
		t.Fatalf("authority = %+v", authority.CertificateAuthority)
	}
	authorities := decodeJSON[[]app.SSHCertificateAuthoritySummary](t)(hisar.ListAllSSHCertificateAuthority())
	if len(authorities) != 1 || authorities[0].ItemID != authorityKey.ID || !authorities[0].CanIssue {
		t.Fatalf("authorities = %+v", authorities)
	}
	if _, err := hisar.IssueSSHCertificate("{"); err == nil {
		t.Error("a broken request was accepted")
	}
	request, err := json.Marshal(app.SSHCertificateIssue{
		AuthorityVaultID: fixture.FamilyVaultID, AuthorityItemID: authorityKey.ID, KeyVaultID: fixture.PersonalVaultID, KeyItemID: laptop.ID,
		Principals: []string{"deploy"}, Extensions: []string{},
	})
	if err != nil {
		t.Fatal(err)
	}
	issued := decodeJSON[app.IssuedSSHCertificate](t)(hisar.IssueSSHCertificate(string(request)))
	if !issued.IsSaved || !slices.Equal(issued.Certificate.Principals, []string{"deploy"}) || len(issued.Certificate.Extensions) != 0 ||
		issued.Certificate.AuthorityTitle != "Prod CA" || len(issued.Key.SSHCertificates) != 1 {
		t.Errorf("issued = %+v", issued)
	}
	plain := decodeJSON[app.ItemDetail](t)(hisar.RemoveSSHCertificateAuthority(fixture.FamilyVaultID, authorityKey.ID))
	if plain.CertificateAuthority != nil {
		t.Errorf("still an authority: %+v", plain.CertificateAuthority)
	}
}
