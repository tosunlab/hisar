package hisarkit

import (
	"encoding/json"
	"errors"

	"github.com/tryhisar/hisar/core/app"
)

// SSH certificates (docs/docs/security/ssh-agent.md#ssh-certificates): an SSH key item can be a certificate authority that issues short-lived user certificates
// for other SSH keys, inside the app. An SSH key's certificate authority and current certificates come with the item
// (app.ItemDetail's "certificateAuthority" and "sshCertificates"). Host certificates are the command line's only.

// SetSSHCertificateAuthority makes an SSH key a certificate authority with the policy in policyJSON
// (app.SSHCertificatePolicy: {"defaultPrincipals", "allowedPrincipals", "defaultValiditySeconds",
// "maximumValiditySeconds", "extensions", "forceCommand", "sourceAddresses"}), or changes its policy, and returns the key
// as app.ItemDetail JSON. Only a member who may edit the key's vault can.
func (hisar *Hisar) SetSSHCertificateAuthority(vaultID, itemID, policyJSON string) (string, error) {
	var policy app.SSHCertificatePolicy
	if err := json.Unmarshal([]byte(policyJSON), &policy); err != nil {
		return "", errors.New("hisarkit: the certificate policy is not JSON")
	}
	return encodeJSON(hisar.service.SetSSHCertificateAuthority(vaultID, itemID, policy))
}

// RemoveSSHCertificateAuthority makes a certificate authority a plain SSH key again and returns it as app.ItemDetail
// JSON; certificates it issued stay valid until they expire.
func (hisar *Hisar) RemoveSSHCertificateAuthority(vaultID, itemID string) (string, error) {
	return encodeJSON(hisar.service.RemoveSSHCertificateAuthority(vaultID, itemID))
}

// ListAllSSHCertificateAuthority returns the certificate authorities of every vault the user can open
// ([]app.SSHCertificateAuthoritySummary: {"vaultId", "vaultName", "itemId", "title", "fingerprint", "keyType", "policy",
// "policyError", "canIssue", "trustedUserCAKeysLine", "knownHostsLine"}) as JSON, those the user may issue with first.
func (hisar *Hisar) ListAllSSHCertificateAuthority() (string, error) {
	return encodeJSON(hisar.service.ListSSHCertificateAuthority())
}

// IssueSSHCertificate signs a user certificate as issueJSON asks (app.SSHCertificateIssue: {"authorityVaultId",
// "authorityItemId", "keyVaultId", "keyItemId", "principals", "validitySeconds", "extensions", "forceCommand",
// "sourceAddresses"}; empty principals, 0 seconds and null extensions are the policy's) and returns
// app.IssuedSSHCertificate JSON ({"certificate", "isSaved", "key"}). The certificate is saved on the key when the user
// may edit its vault.
func (hisar *Hisar) IssueSSHCertificate(issueJSON string) (string, error) {
	var issue app.SSHCertificateIssue
	if err := json.Unmarshal([]byte(issueJSON), &issue); err != nil {
		return "", errors.New("hisarkit: the certificate request is not JSON")
	}
	return encodeJSON(hisar.service.IssueSSHCertificate(issue))
}
