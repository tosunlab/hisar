package sshcert

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/tryhisar/hisar/core/item"
	"github.com/tryhisar/hisar/core/sshkey"
	"golang.org/x/crypto/ssh"
)

// UserRequest asks for a user certificate. Empty Principals are the policy's defaults, a zero Validity its default
// validity, and nil Extensions its extensions; ForceCommand and SourceAddresses add restrictions where the policy has none.
type UserRequest struct {
	KeyID           string
	Principals      []string
	Validity        time.Duration
	Extensions      []string
	ForceCommand    string
	SourceAddresses []string
}

// ResolveUserRequest returns the request with the policy applied: what the certificate will say, which the approval
// shows. It refuses what the policy does not allow.
func ResolveUserRequest(policy Policy, request UserRequest) (UserRequest, error) {
	policy, err := policy.Normalize()
	if err != nil {
		return UserRequest{}, err
	}
	request.KeyID = strings.TrimSpace(request.KeyID)
	if request.KeyID == "" || len(request.KeyID) > 512 || strings.ContainsFunc(request.KeyID, isControl) {
		return UserRequest{}, errors.New("the certificate's key ID must be one line of at most 512 characters")
	}
	if request.Principals, err = normalizePrincipals(request.Principals); err != nil {
		return UserRequest{}, err
	}
	if len(request.Principals) == 0 {
		request.Principals = slices.Clone(policy.DefaultPrincipals)
	}
	if len(request.Principals) == 0 {
		return UserRequest{}, fmt.Errorf("%w; this authority allows %s", ErrNoPrincipal, strings.Join(policy.ListAllowedPrincipals(), ", "))
	}
	allowed := policy.ListAllowedPrincipals()
	for _, principal := range request.Principals {
		if !slices.Contains(allowed, principal) {
			return UserRequest{}, fmt.Errorf("this authority does not issue certificates for %q; it allows %s", principal, strings.Join(allowed, ", "))
		}
	}
	if request.Validity == 0 {
		request.Validity = policy.DefaultValidity
	}
	if request.Validity < MinimumValidity || request.Validity > policy.MaximumValidity {
		return UserRequest{}, fmt.Errorf("choose a validity between 1 minute and %s, this authority's longest", FormatValidity(policy.MaximumValidity))
	}
	if request.Extensions == nil {
		request.Extensions = slices.Clone(policy.Extensions)
	}
	if request.Extensions, err = normalizeExtensions(request.Extensions); err != nil {
		return UserRequest{}, err
	}
	for _, extension := range request.Extensions {
		if !slices.Contains(policy.Extensions, extension) {
			return UserRequest{}, fmt.Errorf("this authority does not grant %s", extension)
		}
	}
	if request.ForceCommand, err = normalizeCommand(request.ForceCommand); err != nil {
		return UserRequest{}, err
	}
	if policy.ForceCommand != "" {
		if request.ForceCommand != "" && request.ForceCommand != policy.ForceCommand {
			return UserRequest{}, fmt.Errorf("this authority's certificates always run %q", policy.ForceCommand)
		}
		request.ForceCommand = policy.ForceCommand
	}
	if request.SourceAddresses, err = normalizeAddresses(request.SourceAddresses); err != nil {
		return UserRequest{}, err
	}
	if len(policy.SourceAddresses) > 0 {
		if len(request.SourceAddresses) > 0 && !slices.Equal(request.SourceAddresses, policy.SourceAddresses) {
			return UserRequest{}, fmt.Errorf("this authority's certificates are always limited to %s", strings.Join(policy.SourceAddresses, ", "))
		}
		request.SourceAddresses = slices.Clone(policy.SourceAddresses)
	}
	return request, nil
}

func isControl(character rune) bool { return character < 0x20 || character == 0x7f }

// IssueUserCertificate signs a user certificate for publicKey with the authority's signer, as ResolveUserRequest shapes
// the request: a random 64-bit serial, valid from ValidAfterSkew before now for request.Validity.
func IssueUserCertificate(authority ssh.Signer, policy Policy, publicKey ssh.PublicKey, request UserRequest, now time.Time, random io.Reader) (*ssh.Certificate, error) {
	resolved, err := ResolveUserRequest(policy, request)
	if err != nil {
		return nil, err
	}
	certificate := &ssh.Certificate{
		Key:             publicKey,
		CertType:        ssh.UserCert,
		KeyId:           resolved.KeyID,
		ValidPrincipals: resolved.Principals,
		ValidAfter:      uint64(now.Add(-ValidAfterSkew).Unix()),
		ValidBefore:     uint64(now.Add(resolved.Validity).Unix()),
		Permissions: ssh.Permissions{
			CriticalOptions: map[string]string{},
			Extensions:      map[string]string{},
		},
	}
	for _, extension := range resolved.Extensions {
		certificate.Permissions.Extensions[extension] = ""
	}
	if resolved.ForceCommand != "" {
		certificate.Permissions.CriticalOptions[OptionForceCommand] = resolved.ForceCommand
	}
	if len(resolved.SourceAddresses) > 0 {
		certificate.Permissions.CriticalOptions[OptionSourceAddress] = strings.Join(resolved.SourceAddresses, ",")
	}
	if err := signCertificate(certificate, authority, random); err != nil {
		return nil, err
	}
	return certificate, nil
}

// HostRequest asks for a host certificate: the host names clients connect to, and a zero Validity is DefaultHostValidity.
type HostRequest struct {
	KeyID     string
	HostNames []string
	Validity  time.Duration
}

// ResolveHostRequest checks a host certificate request and fills in its defaults.
func ResolveHostRequest(request HostRequest) (HostRequest, error) {
	var err error
	if request.HostNames, err = normalizePrincipals(request.HostNames); err != nil {
		return HostRequest{}, err
	}
	if len(request.HostNames) == 0 {
		return HostRequest{}, errors.New("name at least one host name the server is reached by")
	}
	request.KeyID = strings.TrimSpace(request.KeyID)
	if request.KeyID == "" {
		request.KeyID = request.HostNames[0]
	}
	if len(request.KeyID) > 512 || strings.ContainsFunc(request.KeyID, isControl) {
		return HostRequest{}, errors.New("the certificate's key ID must be one line of at most 512 characters")
	}
	if request.Validity == 0 {
		request.Validity = DefaultHostValidity
	}
	if request.Validity < MinimumValidity || request.Validity > MaximumHostValidity {
		return HostRequest{}, fmt.Errorf("choose a validity between 1 minute and %s", FormatValidity(MaximumHostValidity))
	}
	return request, nil
}

// IssueHostCertificate signs a host certificate for hostKey; any certificate authority may sign host certificates.
func IssueHostCertificate(authority ssh.Signer, hostKey ssh.PublicKey, request HostRequest, now time.Time, random io.Reader) (*ssh.Certificate, error) {
	resolved, err := ResolveHostRequest(request)
	if err != nil {
		return nil, err
	}
	if _, isCertificate := hostKey.(*ssh.Certificate); isCertificate {
		return nil, errors.New("give the host's public key, not a certificate")
	}
	certificate := &ssh.Certificate{
		Key:             hostKey,
		CertType:        ssh.HostCert,
		KeyId:           resolved.KeyID,
		ValidPrincipals: resolved.HostNames,
		ValidAfter:      uint64(now.Add(-ValidAfterSkew).Unix()),
		ValidBefore:     uint64(now.Add(resolved.Validity).Unix()),
	}
	if err := signCertificate(certificate, authority, random); err != nil {
		return nil, err
	}
	return certificate, nil
}

// signCertificate sets a random serial and signs: Ed25519 and ECDSA with their own algorithm, RSA with rsa-sha2-512.
func signCertificate(certificate *ssh.Certificate, authority ssh.Signer, random io.Reader) error {
	if random == nil {
		random = rand.Reader
	}
	var serial [8]byte
	if _, err := io.ReadFull(random, serial[:]); err != nil {
		return fmt.Errorf("sshcert: serial: %w", err)
	}
	certificate.Serial = binary.BigEndian.Uint64(serial[:])
	if algorithmSigner, isAlgorithmSigner := authority.(ssh.AlgorithmSigner); isAlgorithmSigner && authority.PublicKey().Type() == ssh.KeyAlgoRSA {
		// A parsed RSA key would sign with rsa-sha2-256, its first algorithm; OpenSSH's ssh-keygen signs with SHA-512.
		restricted, err := ssh.NewSignerWithAlgorithms(algorithmSigner, []string{ssh.KeyAlgoRSASHA512})
		if err != nil {
			return fmt.Errorf("sshcert: sign: %w", err)
		}
		authority = restricted
	}
	if err := certificate.SignCert(random, authority); err != nil {
		return fmt.Errorf("sshcert: sign: %w", err)
	}
	return nil
}

// ReadAuthoritySigner returns the signer and policy of an ssh-key item that is a certificate authority.
func ReadAuthoritySigner(authorityItem *item.Item) (ssh.Signer, Policy, error) {
	policy, err := ReadPolicy(authorityItem)
	if err != nil {
		return nil, Policy{}, err
	}
	signer, err := sshkey.ParseKeyMaterial([]byte(authorityItem.Details.PrivateKey))
	if err != nil {
		return nil, Policy{}, errors.New("the certificate authority's private key could not be read")
	}
	return signer, policy, nil
}

// ReadItemPublicKey returns an ssh-key item's public key.
func ReadItemPublicKey(keyItem *item.Item) (ssh.PublicKey, error) {
	if !keyItem.IsCategory(item.CategorySSHKey) || keyItem.Overview.PublicKey == "" {
		return nil, errors.New("choose an SSH key")
	}
	publicKey, _, _, _, err := ssh.ParseAuthorizedKey([]byte(keyItem.Overview.PublicKey))
	if err != nil {
		return nil, fmt.Errorf("the SSH key's public key could not be read: %w", err)
	}
	return publicKey, nil
}

// BuildKeyID is a user certificate's key ID, which sshd logs on every sign-in: the account's email and the key's title.
func BuildKeyID(email, keyTitle string) string {
	keyTitle = strings.Join(strings.FieldsFunc(keyTitle, func(character rune) bool { return isControl(character) || character == '\n' }), " ")
	if keyTitle == "" {
		return email
	}
	return fmt.Sprintf("%s (%s)", email, keyTitle)
}
