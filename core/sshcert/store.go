package sshcert

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/tryhisar/hisar/core/item"
	"golang.org/x/crypto/ssh"
)

// MaximumStoredCertificates is how many current certificates a key item keeps; issuing another drops the oldest.
const MaximumStoredCertificates = 8

// Description is a certificate as the apps and the CLI show it.
type Description struct {
	Type                 string
	KeyID                string
	Serial               uint64
	Principals           []string
	ValidAfter           time.Time
	ValidBefore          time.Time
	Extensions           []string
	ForceCommand         string
	SourceAddresses      []string
	KeyFingerprint       string
	AuthorityFingerprint string
}

const (
	TypeUser = "user"
	TypeHost = "host"
)

// Describe reads what a certificate says.
func Describe(certificate *ssh.Certificate) Description {
	description := Description{
		Type:                 TypeUser,
		KeyID:                certificate.KeyId,
		Serial:               certificate.Serial,
		Principals:           slices.Clone(certificate.ValidPrincipals),
		ValidAfter:           time.Unix(int64(min(certificate.ValidAfter, 1<<62)), 0).UTC(),
		ValidBefore:          time.Unix(int64(min(certificate.ValidBefore, 1<<62)), 0).UTC(),
		ForceCommand:         certificate.CriticalOptions[OptionForceCommand],
		SourceAddresses:      splitList(certificate.CriticalOptions[OptionSourceAddress]),
		KeyFingerprint:       ssh.FingerprintSHA256(certificate.Key),
		AuthorityFingerprint: ssh.FingerprintSHA256(certificate.SignatureKey),
	}
	if certificate.CertType == ssh.HostCert {
		description.Type = TypeHost
	}
	for extension := range certificate.Extensions {
		description.Extensions = append(description.Extensions, extension)
	}
	sort.Strings(description.Extensions)
	return description
}

// Format writes a certificate as an authorized_keys line, the format of id_ed25519-cert.pub, with its key ID as comment.
func Format(certificate *ssh.Certificate) string {
	line := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(certificate)))
	if comment := strings.Join(strings.Fields(certificate.KeyId), " "); comment != "" {
		line += " " + comment
	}
	return line
}

// Parse reads a certificate in the authorized_keys format.
func Parse(text string) (*ssh.Certificate, error) {
	publicKey, _, _, _, err := ssh.ParseAuthorizedKey([]byte(text))
	if err != nil {
		return nil, fmt.Errorf("sshcert: %w", err)
	}
	certificate, isCertificate := publicKey.(*ssh.Certificate)
	if !isCertificate {
		return nil, errors.New("sshcert: not a certificate")
	}
	return certificate, nil
}

// IsCurrent reports whether the certificate is valid at now.
func IsCurrent(certificate *ssh.Certificate, now time.Time) bool {
	unix := now.Unix()
	if unix < 0 {
		return false
	}
	return uint64(unix) >= certificate.ValidAfter && (certificate.ValidBefore == ssh.CertTimeInfinity || uint64(unix) < certificate.ValidBefore)
}

// ListCurrentCertificates returns the certificates stored on a key item that are for its key and valid at now, newest
// first; expired and unreadable ones are left out.
func ListCurrentCertificates(keyItem *item.Item, now time.Time) []*ssh.Certificate {
	publicKey, err := ReadItemPublicKey(keyItem)
	if err != nil {
		return nil
	}
	return FilterCurrentCertificates(publicKey, item.ListSSHCertificates(keyItem), now)
}

// FilterCurrentCertificates parses certificates stored for publicKey and keeps those valid at now, newest first.
func FilterCurrentCertificates(publicKey ssh.PublicKey, texts []string, now time.Time) []*ssh.Certificate {
	certificates := []*ssh.Certificate{}
	for index := len(texts) - 1; index >= 0; index-- {
		certificate, err := Parse(texts[index])
		if err != nil || !bytes.Equal(certificate.Key.Marshal(), publicKey.Marshal()) || !IsCurrent(certificate, now) {
			continue
		}
		certificates = append(certificates, certificate)
	}
	return certificates
}

// AddCertificate keeps a new certificate on its key item and drops the expired ones, and the oldest beyond
// MaximumStoredCertificates.
func AddCertificate(keyItem *item.Item, certificate *ssh.Certificate, now time.Time) error {
	publicKey, err := ReadItemPublicKey(keyItem)
	if err != nil {
		return err
	}
	if !bytes.Equal(certificate.Key.Marshal(), publicKey.Marshal()) {
		return errors.New("the certificate is for another key")
	}
	current := FilterCurrentCertificates(publicKey, item.ListSSHCertificates(keyItem), now)
	slices.Reverse(current)
	current = append(current, certificate)
	if len(current) > MaximumStoredCertificates {
		current = current[len(current)-MaximumStoredCertificates:]
	}
	texts := make([]string, 0, len(current))
	for _, kept := range current {
		texts = append(texts, Format(kept))
	}
	item.SetSSHCertificates(keyItem, texts)
	return nil
}

// TrustedUserCAKeysLine is the line for the file sshd_config's TrustedUserCAKeys names: the authority's public key.
func TrustedUserCAKeysLine(authorityPublicKey ssh.PublicKey, comment string) string {
	line := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(authorityPublicKey)))
	if comment = strings.Join(strings.Fields(comment), " "); comment != "" {
		line += " " + comment
	}
	return line
}

// CertAuthorityLine is the known_hosts line that trusts host certificates the authority signs for hosts matching
// hostPattern (such as *.example.com; * when empty).
func CertAuthorityLine(authorityPublicKey ssh.PublicKey, hostPattern, comment string) string {
	hostPattern = strings.Join(strings.Fields(hostPattern), ",")
	if hostPattern == "" {
		hostPattern = "*"
	}
	return "@cert-authority " + hostPattern + " " + TrustedUserCAKeysLine(authorityPublicKey, comment)
}
