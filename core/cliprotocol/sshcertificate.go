package cliprotocol

// FeatureSSHCertificates: the ssh.* requests of SSH certificate authorities (docs/docs/security/ssh-agent.md#ssh-certificates), and Request.SSHAuthority and
// Request.SSHCertificate.
const FeatureSSHCertificates = "ssh-certificates"

// The SSH certificate requests need FeatureSSHCertificates. ssh.certificates.issue and ssh.host-certificates.issue ask
// every time, even in an approved terminal, and the approval shows what the certificate will say.
const (
	TypeListSSHAuthority        = "ssh.authorities.list"
	TypeCreateSSHAuthority      = "ssh.authorities.create"
	TypeSetSSHAuthority         = "ssh.authorities.set"
	TypeRemoveSSHAuthority      = "ssh.authorities.remove"
	TypeIssueSSHCertificate     = "ssh.certificates.issue"
	TypeListSSHCertificate      = "ssh.certificates.list"
	TypeIssueSSHHostCertificate = "ssh.host-certificates.issue"
)

// IsSSHCertificateIssue reports whether requestType signs a certificate.
func IsSSHCertificateIssue(requestType string) bool {
	return requestType == TypeIssueSSHCertificate || requestType == TypeIssueSSHHostCertificate
}

// SSHAuthorityPolicy is a certificate authority's policy: validities in seconds (0 for the defaults, 8 hours and at most
// 24), and null Extensions for the defaults.
type SSHAuthorityPolicy struct {
	DefaultPrincipals      []string `json:"defaultPrincipals,omitempty"`
	AllowedPrincipals      []string `json:"allowedPrincipals,omitempty"`
	DefaultValiditySeconds int64    `json:"defaultValiditySeconds,omitempty"`
	MaximumValiditySeconds int64    `json:"maximumValiditySeconds,omitempty"`
	Extensions             []string `json:"extensions"`
	ForceCommand           string   `json:"forceCommand,omitempty"`
	SourceAddresses        []string `json:"sourceAddresses,omitempty"`
}

// SSHAuthorityChange is what ssh.authorities.create and .set send: the policy, and for create the new key's type
// (ed25519 or rsa), with Request.Name its title and Request.VaultID its vault. set names the key in Request.VaultID and
// Request.ItemID.
type SSHAuthorityChange struct {
	KeyType string             `json:"keyType,omitempty"`
	Policy  SSHAuthorityPolicy `json:"policy"`
}

// SSHCertificateChange is what ssh.certificates.issue (a user certificate for the key item) and
// ssh.host-certificates.issue (a host certificate for HostPublicKey, an authorized_keys line) ask for. Empty principals
// and a zero validity are the authority's defaults, null Extensions its extensions.
type SSHCertificateChange struct {
	AuthorityVaultID string   `json:"authorityVaultID"`
	AuthorityItemID  string   `json:"authorityItemID"`
	KeyVaultID       string   `json:"keyVaultID,omitempty"`
	KeyItemID        string   `json:"keyItemID,omitempty"`
	Principals       []string `json:"principals,omitempty"`
	ValiditySeconds  int64    `json:"validitySeconds,omitempty"`
	Extensions       []string `json:"extensions"`
	ForceCommand     string   `json:"forceCommand,omitempty"`
	SourceAddresses  []string `json:"sourceAddresses,omitempty"`
	HostPublicKey    string   `json:"hostPublicKey,omitempty"`
	HostNames        []string `json:"hostNames,omitempty"`
}

// SSHAuthority is one certificate authority; CanIssue says whether the user may edit its vault, which issuing needs.
type SSHAuthority struct {
	VaultID               string             `json:"vaultID"`
	VaultName             string             `json:"vaultName"`
	ItemID                string             `json:"itemID"`
	Title                 string             `json:"title"`
	Fingerprint           string             `json:"fingerprint"`
	KeyType               string             `json:"keyType"`
	Policy                SSHAuthorityPolicy `json:"policy"`
	PolicyError           string             `json:"policyError,omitempty"`
	CanIssue              bool               `json:"canIssue"`
	TrustedUserCAKeysLine string             `json:"trustedUserCAKeysLine"`
	KnownHostsLine        string             `json:"knownHostsLine"`
}

type SSHAuthorityListResult struct {
	Authorities []SSHAuthority `json:"authorities"`
}

// SSHCertificate is an issued certificate: Text is the authorized_keys line (id_ed25519-cert.pub), Serial decimal and the
// times RFC 3339. For a user certificate the Key fields name the key, and IsSaved says the key item keeps it, so the SSH
// agent offers it.
type SSHCertificate struct {
	Text                 string   `json:"text"`
	Type                 string   `json:"type"`
	KeyID                string   `json:"keyID"`
	Serial               string   `json:"serial"`
	Principals           []string `json:"principals"`
	ValidAfter           string   `json:"validAfter"`
	ValidBefore          string   `json:"validBefore"`
	Extensions           []string `json:"extensions"`
	ForceCommand         string   `json:"forceCommand,omitempty"`
	SourceAddresses      []string `json:"sourceAddresses,omitempty"`
	KeyFingerprint       string   `json:"keyFingerprint"`
	AuthorityFingerprint string   `json:"authorityFingerprint"`
	AuthorityTitle       string   `json:"authorityTitle,omitempty"`
	KeyVaultID           string   `json:"keyVaultID,omitempty"`
	KeyVaultName         string   `json:"keyVaultName,omitempty"`
	KeyItemID            string   `json:"keyItemID,omitempty"`
	KeyTitle             string   `json:"keyTitle,omitempty"`
	IsSaved              bool     `json:"isSaved,omitempty"`
}

type SSHCertificateListResult struct {
	Certificates []SSHCertificate `json:"certificates"`
}
