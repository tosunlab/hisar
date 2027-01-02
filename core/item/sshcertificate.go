package item

import (
	"slices"
	"strings"
)

// An ssh-key item becomes an SSH certificate authority (docs/docs/security/ssh-agent.md#ssh-certificates) when it holds the custom field
// FieldCertificateAuthority; its policy is in the other CA fields, with fixed names, so an older app keeps them as custom
// fields when it edits the key. core/sshcert reads and checks the policy.
const (
	FieldCertificateAuthority   = "Certificate authority"
	FieldCADefaultPrincipals    = "CA default principals"
	FieldCAAllowedPrincipals    = "CA allowed principals"
	FieldCADefaultValidity      = "CA default validity"
	FieldCAMaximumValidity      = "CA maximum validity"
	FieldCAExtensions           = "CA extensions"
	FieldCAForceCommand         = "CA force command"
	FieldCASourceAddresses      = "CA source addresses"
	CertificateAuthorityEnabled = "yes"
)

// FieldSSHCertificate is a certificate issued for an ssh-key item's key, one field per certificate, in the authorized_keys
// format; the SSH agent offers each current one with the key.
const FieldSSHCertificate = "SSH certificate"

// CertificateAuthority is the policy of an ssh-key item that is a certificate authority, as its fields store it: lists
// are comma-separated, validities durations such as 8h or 7d. Enabled is CertificateAuthorityEnabled for an authority.
type CertificateAuthority struct {
	Enabled           string
	DefaultPrincipals string
	AllowedPrincipals string
	DefaultValidity   string
	MaximumValidity   string
	Extensions        string
	ForceCommand      string
	SourceAddresses   string
}

var certificateAuthorityFields = []NamedField[CertificateAuthority]{
	{FieldCertificateAuthority, false, func(authority *CertificateAuthority) *string { return &authority.Enabled }},
	{FieldCADefaultPrincipals, false, func(authority *CertificateAuthority) *string { return &authority.DefaultPrincipals }},
	{FieldCAAllowedPrincipals, false, func(authority *CertificateAuthority) *string { return &authority.AllowedPrincipals }},
	{FieldCADefaultValidity, false, func(authority *CertificateAuthority) *string { return &authority.DefaultValidity }},
	{FieldCAMaximumValidity, false, func(authority *CertificateAuthority) *string { return &authority.MaximumValidity }},
	{FieldCAExtensions, false, func(authority *CertificateAuthority) *string { return &authority.Extensions }},
	{FieldCAForceCommand, false, func(authority *CertificateAuthority) *string { return &authority.ForceCommand }},
	{FieldCASourceAddresses, false, func(authority *CertificateAuthority) *string { return &authority.SourceAddresses }},
}

// ReadCertificateAuthority returns an ssh-key item's certificate authority policy, whether it is an authority, and the
// item's other custom fields. Any other item is no authority.
func ReadCertificateAuthority(vaultItem *Item) (CertificateAuthority, bool, []Field) {
	if !vaultItem.IsCategory(CategorySSHKey) {
		return CertificateAuthority{}, false, slices.Clone(vaultItem.Details.Fields)
	}
	authority, otherFields := readRecord(vaultItem, certificateAuthorityFields)
	return authority, strings.EqualFold(strings.TrimSpace(authority.Enabled), CertificateAuthorityEnabled), otherFields
}

// WriteCertificateAuthority stores authority as the item's first custom fields, or removes every CA field when it is nil;
// the item's other custom fields stay as they are.
func WriteCertificateAuthority(vaultItem *Item, authority *CertificateAuthority) {
	_, otherFields := readRecord(vaultItem, certificateAuthorityFields)
	if authority == nil {
		vaultItem.Details.Fields = nil
		if len(otherFields) > 0 {
			vaultItem.Details.Fields = otherFields
		}
		return
	}
	record := *authority
	record.Enabled = CertificateAuthorityEnabled
	writeRecord(vaultItem, record, certificateAuthorityFields, otherFields)
}

// ListSSHCertificates returns the certificates stored on an ssh-key item, in the order they were added.
func ListSSHCertificates(vaultItem *Item) []string {
	certificates := []string{}
	for _, field := range vaultItem.Details.Fields {
		if strings.EqualFold(field.Name, FieldSSHCertificate) {
			certificates = append(certificates, field.Value)
		}
	}
	return certificates
}

// SetSSHCertificates replaces the item's certificate fields with certificates, after its other custom fields.
func SetSSHCertificates(vaultItem *Item, certificates []string) {
	fields := slices.DeleteFunc(slices.Clone(vaultItem.Details.Fields), isSSHCertificateField)
	for _, certificate := range certificates {
		fields = append(fields, Field{Name: FieldSSHCertificate, Value: certificate})
	}
	vaultItem.Details.Fields = nil
	if len(fields) > 0 {
		vaultItem.Details.Fields = fields
	}
}

// RemoveSSHCertificateFields returns fields without the certificate fields, which the apps show apart from custom fields.
func RemoveSSHCertificateFields(fields []Field) []Field {
	return slices.DeleteFunc(slices.Clone(fields), isSSHCertificateField)
}

func isSSHCertificateField(field Field) bool {
	return strings.EqualFold(field.Name, FieldSSHCertificate)
}
