package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/tryhisar/hisar/core/apitypes"
	"github.com/tryhisar/hisar/core/item"
	"github.com/tryhisar/hisar/core/session"
	"github.com/tryhisar/hisar/core/sshcert"
	"github.com/tryhisar/hisar/core/sshkey"
	"golang.org/x/crypto/ssh"
)

// SSHCertificatePolicy is a certificate authority's policy (docs/docs/security/ssh-agent.md#ssh-certificates) as the UI edits it; validities are in seconds, and
// nil Extensions are the defaults.
type SSHCertificatePolicy struct {
	DefaultPrincipals      []string `json:"defaultPrincipals"`
	AllowedPrincipals      []string `json:"allowedPrincipals"`
	DefaultValiditySeconds int64    `json:"defaultValiditySeconds"`
	MaximumValiditySeconds int64    `json:"maximumValiditySeconds"`
	Extensions             []string `json:"extensions"`
	ForceCommand           string   `json:"forceCommand"`
	SourceAddresses        []string `json:"sourceAddresses"`
}

// ItemSSHCertificateAuthority is what an SSH key that is a certificate authority shows: its policy, or PolicyError when
// the stored policy does not read, and the lines servers and clients trust it with.
type ItemSSHCertificateAuthority struct {
	Policy      SSHCertificatePolicy `json:"policy"`
	PolicyError string               `json:"policyError,omitempty"`
	// TrustedUserCAKeysLine goes into the file sshd_config's TrustedUserCAKeys names; KnownHostsLine into known_hosts.
	TrustedUserCAKeysLine string `json:"trustedUserCAKeysLine"`
	KnownHostsLine        string `json:"knownHostsLine"`
}

// ItemSSHCertificate is a certificate as the apps show it. Serial is decimal (JavaScript cannot hold 64 bits); times are
// RFC 3339. AuthorityTitle names the certificate authority when this account can see it.
type ItemSSHCertificate struct {
	Text                 string   `json:"text"`
	Type                 string   `json:"type"`
	KeyID                string   `json:"keyId"`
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
}

// SSHCertificateAuthoritySummary is one certificate authority the user can see; CanIssue says whether they may edit its
// vault, which issuing needs.
type SSHCertificateAuthoritySummary struct {
	VaultID     string               `json:"vaultId"`
	VaultName   string               `json:"vaultName"`
	ItemID      string               `json:"itemId"`
	Title       string               `json:"title"`
	Fingerprint string               `json:"fingerprint"`
	KeyType     string               `json:"keyType"`
	Policy      SSHCertificatePolicy `json:"policy"`
	PolicyError string               `json:"policyError,omitempty"`
	CanIssue    bool                 `json:"canIssue"`
	// TrustedUserCAKeysLine and KnownHostsLine are the authority's trust lines, as on its item.
	TrustedUserCAKeysLine string `json:"trustedUserCAKeysLine"`
	KnownHostsLine        string `json:"knownHostsLine"`
}

// SSHCertificateIssue asks for a user certificate for the key item with the authority item. Empty Principals are the
// policy's defaults, 0 seconds its default validity, nil Extensions its extensions.
type SSHCertificateIssue struct {
	AuthorityVaultID string   `json:"authorityVaultId"`
	AuthorityItemID  string   `json:"authorityItemId"`
	KeyVaultID       string   `json:"keyVaultId"`
	KeyItemID        string   `json:"keyItemId"`
	Principals       []string `json:"principals"`
	ValiditySeconds  int64    `json:"validitySeconds"`
	Extensions       []string `json:"extensions"`
	ForceCommand     string   `json:"forceCommand"`
	SourceAddresses  []string `json:"sourceAddresses"`
}

// IssuedSSHCertificate is a new certificate and the key item it was saved on; IsSaved is false when the key's vault is
// one the user may not edit, so only this answer holds the certificate.
type IssuedSSHCertificate struct {
	Certificate ItemSSHCertificate `json:"certificate"`
	IsSaved     bool               `json:"isSaved"`
	Key         ItemDetail         `json:"key"`
}

// ResolvedSSHCertificateIssue is an issue request with the policy applied, and the names the approval shows.
type ResolvedSSHCertificateIssue struct {
	Issue          SSHCertificateIssue
	AuthorityTitle string
	KeyTitle       string
	Request        sshcert.UserRequest
}

func convertToSSHCertificatePolicy(policy sshcert.Policy) SSHCertificatePolicy {
	return SSHCertificatePolicy{
		DefaultPrincipals: orEmpty(policy.DefaultPrincipals), AllowedPrincipals: orEmpty(policy.AllowedPrincipals),
		DefaultValiditySeconds: int64(policy.DefaultValidity / time.Second), MaximumValiditySeconds: int64(policy.MaximumValidity / time.Second),
		Extensions: orEmpty(policy.Extensions), ForceCommand: policy.ForceCommand, SourceAddresses: orEmpty(policy.SourceAddresses),
	}
}

// ConvertFromSSHCertificatePolicy is shared with hisar's standalone backend.
func ConvertFromSSHCertificatePolicy(policy SSHCertificatePolicy) sshcert.Policy {
	return sshcert.Policy{
		DefaultPrincipals: policy.DefaultPrincipals, AllowedPrincipals: policy.AllowedPrincipals,
		DefaultValidity: time.Duration(policy.DefaultValiditySeconds) * time.Second, MaximumValidity: time.Duration(policy.MaximumValiditySeconds) * time.Second,
		Extensions: policy.Extensions, ForceCommand: policy.ForceCommand, SourceAddresses: policy.SourceAddresses,
	}
}

func orEmpty(values []string) []string {
	if values == nil {
		return []string{}
	}
	return slices.Clone(values)
}

// ConvertToItemSSHCertificate describes a certificate for the apps and the CLI.
func ConvertToItemSSHCertificate(certificate *ssh.Certificate) ItemSSHCertificate {
	description := sshcert.Describe(certificate)
	return ItemSSHCertificate{
		Text: sshcert.Format(certificate), Type: description.Type, KeyID: description.KeyID, Serial: strconv.FormatUint(description.Serial, 10),
		Principals: orEmpty(description.Principals), ValidAfter: description.ValidAfter.Format(time.RFC3339), ValidBefore: description.ValidBefore.Format(time.RFC3339),
		Extensions: orEmpty(description.Extensions), ForceCommand: description.ForceCommand, SourceAddresses: description.SourceAddresses,
		KeyFingerprint: description.KeyFingerprint, AuthorityFingerprint: description.AuthorityFingerprint,
	}
}

// describeSSHKeyItem fills in an SSH key's certificate authority and current certificates, and returns its custom fields
// without theirs.
func describeSSHKeyItem(detail *ItemDetail, vaultItem *item.Item, now time.Time) []item.Field {
	_, isAuthority, fields := item.ReadCertificateAuthority(vaultItem)
	if isAuthority {
		authority := &ItemSSHCertificateAuthority{}
		if policy, err := sshcert.ReadPolicy(vaultItem); err != nil {
			authority.PolicyError = err.Error()
		} else {
			authority.Policy = convertToSSHCertificatePolicy(policy)
		}
		authority.TrustedUserCAKeysLine, authority.KnownHostsLine = buildTrustLines(vaultItem)
		detail.CertificateAuthority = authority
	}
	for _, certificate := range sshcert.ListCurrentCertificates(vaultItem, now) {
		detail.SSHCertificates = append(detail.SSHCertificates, ConvertToItemSSHCertificate(certificate))
	}
	return item.RemoveSSHCertificateFields(fields)
}

// buildTrustLines returns an authority's TrustedUserCAKeys and @cert-authority lines, commented with its title.
func buildTrustLines(authorityItem *item.Item) (string, string) {
	publicKey, err := sshcert.ReadItemPublicKey(authorityItem)
	if err != nil {
		return "", ""
	}
	return sshcert.TrustedUserCAKeysLine(publicKey, authorityItem.Overview.Title), sshcert.CertAuthorityLine(publicKey, "*", authorityItem.Overview.Title)
}

// nameCertificateAuthorities names each certificate's authority from the authorities loaded. It needs s.mutex.
func (s *Service) nameCertificateAuthorities(detail *ItemDetail) {
	for index := range detail.SSHCertificates {
		certificate := &detail.SSHCertificates[index]
		for _, items := range s.itemsByVaultID {
			for itemIndex := range items {
				candidate := &items[itemIndex]
				if candidate.IsCategory(item.CategorySSHKey) && candidate.Overview.Fingerprint == certificate.AuthorityFingerprint {
					certificate.AuthorityTitle = candidate.Overview.Title
				}
			}
		}
	}
}

// loadItem returns an item of the vault, reading the vault first when it is not loaded. It needs s.mutex.
func (s *Service) loadItem(ctx context.Context, vault *session.Vault, itemID string) (*item.Item, error) {
	if _, isLoaded := s.itemsByVaultID[vault.ID]; !isLoaded {
		if _, err := s.readVaultItems(ctx, vault); err != nil {
			return nil, err
		}
	}
	return s.findItem(vault.ID, itemID)
}

// SetSSHCertificateAuthority makes an SSH key a certificate authority with policy, or changes its policy. Only a member
// who may edit the key's vault can.
func (s *Service) SetSSHCertificateAuthority(vaultID, itemID string, policy SSHCertificatePolicy) (ItemDetail, error) {
	converted := ConvertFromSSHCertificatePolicy(policy)
	return s.changeSSHCertificateAuthority(vaultID, itemID, &converted)
}

// RemoveSSHCertificateAuthority makes a certificate authority a plain SSH key again; certificates it issued stay valid
// until they expire.
func (s *Service) RemoveSSHCertificateAuthority(vaultID, itemID string) (ItemDetail, error) {
	return s.changeSSHCertificateAuthority(vaultID, itemID, nil)
}

func (s *Service) changeSSHCertificateAuthority(vaultID, itemID string, policy *sshcert.Policy) (ItemDetail, error) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if err := s.requireUnlocked(); err != nil {
		return ItemDetail{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	vault, err := s.findVault(ctx, vaultID)
	if err != nil {
		return ItemDetail{}, err
	}
	if !apitypes.CanWriteItems(vault.Role) {
		return ItemDetail{}, fmt.Errorf("only members who may edit “%s” can change its certificate authorities", vault.Name)
	}
	cachedItem, err := s.loadItem(ctx, vault, itemID)
	if err != nil {
		return ItemDetail{}, err
	}
	// Hisar signs certificates with the authority's private key itself; a security key SSH key's private key stays on the
	// security key, so it cannot be an authority.
	if policy != nil && sshkey.IsSecurityKeyFile([]byte(cachedItem.Details.PrivateKey)) {
		return ItemDetail{}, errors.New("a security key SSH key can't be a certificate authority")
	}
	changed := *cachedItem
	changed.Details.Fields = slices.Clone(cachedItem.Details.Fields)
	if err := sshcert.WritePolicy(&changed, policy); err != nil {
		return ItemDetail{}, err
	}
	if err := s.saveSessionItem(ctx, vault, &changed); err != nil {
		return ItemDetail{}, convertError(err)
	}
	s.replaceCachedItem(vaultID, changed)
	detail := s.describeItem(&changed)
	return detail, nil
}

// ListSSHCertificateAuthority lists the certificate authorities in every vault the user can open, those they may issue
// with first.
func (s *Service) ListSSHCertificateAuthority() ([]SSHCertificateAuthoritySummary, error) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if err := s.requireUnlocked(); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if s.vaultsByID == nil {
		if err := s.loadVaults(ctx); err != nil {
			return nil, err
		}
	}
	authorities := []SSHCertificateAuthoritySummary{}
	for _, vault := range s.vaultsByID {
		items, isLoaded := s.itemsByVaultID[vault.ID]
		if !isLoaded {
			read, err := s.readVaultItems(ctx, vault)
			if err != nil {
				return nil, err
			}
			items = read.Items
		}
		for index := range items {
			authorityItem := &items[index]
			if summary, isAuthority := DescribeSSHCertificateAuthority(vault, authorityItem); isAuthority {
				authorities = append(authorities, summary)
			}
		}
	}
	slices.SortFunc(authorities, func(first, second SSHCertificateAuthoritySummary) int {
		if first.CanIssue != second.CanIssue {
			if first.CanIssue {
				return -1
			}
			return 1
		}
		return strings.Compare(strings.ToLower(first.Title), strings.ToLower(second.Title))
	})
	return authorities, nil
}

// DescribeSSHCertificateAuthority summarizes an item of vault that is a certificate authority; it is shared with hisar's
// standalone backend.
func DescribeSSHCertificateAuthority(vault *session.Vault, authorityItem *item.Item) (SSHCertificateAuthoritySummary, bool) {
	if _, isAuthority, _ := item.ReadCertificateAuthority(authorityItem); !isAuthority {
		return SSHCertificateAuthoritySummary{}, false
	}
	summary := SSHCertificateAuthoritySummary{
		VaultID: vault.ID, VaultName: vault.Name, ItemID: authorityItem.ID, Title: authorityItem.Overview.Title,
		Fingerprint: authorityItem.Overview.Fingerprint, KeyType: authorityItem.Overview.KeyType, CanIssue: apitypes.CanWriteItems(vault.Role),
	}
	if policy, err := sshcert.ReadPolicy(authorityItem); err != nil {
		summary.PolicyError, summary.CanIssue = err.Error(), false
	} else {
		summary.Policy = convertToSSHCertificatePolicy(policy)
	}
	summary.TrustedUserCAKeysLine, summary.KnownHostsLine = buildTrustLines(authorityItem)
	return summary, true
}

// findAuthority returns a certificate authority the user may issue with: only members who may edit its vault can, since
// issuing is a use of its private key as much as a change. It needs s.mutex.
func (s *Service) findAuthority(ctx context.Context, vaultID, itemID string) (*session.Vault, *item.Item, error) {
	vault, err := s.findVault(ctx, vaultID)
	if err != nil {
		return nil, nil, err
	}
	authorityItem, err := s.loadItem(ctx, vault, itemID)
	if err != nil {
		return nil, nil, err
	}
	if _, isAuthority, _ := item.ReadCertificateAuthority(authorityItem); !isAuthority {
		return nil, nil, sshcert.ErrNotAuthority
	}
	if !apitypes.CanWriteItems(vault.Role) {
		return nil, nil, fmt.Errorf("only members who may edit “%s” can issue certificates with “%s”", vault.Name, authorityItem.Overview.Title)
	}
	return vault, authorityItem, nil
}

// resolveSSHCertificateIssue applies the authority's policy to an issue request, for the approval to show exactly what the
// certificate will say. It needs s.mutex.
func (s *Service) resolveSSHCertificateIssue(ctx context.Context, issue SSHCertificateIssue) (ResolvedSSHCertificateIssue, *item.Item, *item.Item, error) {
	_, authorityItem, err := s.findAuthority(ctx, issue.AuthorityVaultID, issue.AuthorityItemID)
	if err != nil {
		return ResolvedSSHCertificateIssue{}, nil, nil, err
	}
	policy, err := sshcert.ReadPolicy(authorityItem)
	if err != nil {
		return ResolvedSSHCertificateIssue{}, nil, nil, err
	}
	keyVault, err := s.findVault(ctx, issue.KeyVaultID)
	if err != nil {
		return ResolvedSSHCertificateIssue{}, nil, nil, err
	}
	keyItem, err := s.loadItem(ctx, keyVault, issue.KeyItemID)
	if err != nil {
		return ResolvedSSHCertificateIssue{}, nil, nil, err
	}
	if !keyItem.IsCategory(item.CategorySSHKey) {
		return ResolvedSSHCertificateIssue{}, nil, nil, errors.New("choose an SSH key to certify")
	}
	request, err := sshcert.ResolveUserRequest(policy, sshcert.UserRequest{
		KeyID: sshcert.BuildKeyID(s.state.Email, keyItem.Overview.Title), Principals: issue.Principals,
		Validity: time.Duration(issue.ValiditySeconds) * time.Second, Extensions: issue.Extensions,
		ForceCommand: issue.ForceCommand, SourceAddresses: issue.SourceAddresses,
	})
	if err != nil {
		return ResolvedSSHCertificateIssue{}, nil, nil, err
	}
	resolved := issue
	resolved.Principals, resolved.ValiditySeconds = request.Principals, int64(request.Validity/time.Second)
	resolved.Extensions, resolved.ForceCommand, resolved.SourceAddresses = request.Extensions, request.ForceCommand, request.SourceAddresses
	return ResolvedSSHCertificateIssue{Issue: resolved, AuthorityTitle: authorityItem.Overview.Title, KeyTitle: keyItem.Overview.Title, Request: request}, authorityItem, keyItem, nil
}

// ResolveSSHCertificateIssue is resolveSSHCertificateIssue for the command-line approval, which shows the result.
func ResolveSSHCertificateIssue(s *Service, issue SSHCertificateIssue) (ResolvedSSHCertificateIssue, error) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if err := s.requireUnlocked(); err != nil {
		return ResolvedSSHCertificateIssue{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	resolved, _, _, err := s.resolveSSHCertificateIssue(ctx, issue)
	return resolved, err
}

// IssueSSHCertificate signs a user certificate for an SSH key with a certificate authority, inside the app: the
// authority's private key never leaves it. The certificate is saved on the key, where the SSH agent offers it, when the
// user may edit the key's vault.
func (s *Service) IssueSSHCertificate(issue SSHCertificateIssue) (IssuedSSHCertificate, error) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if err := s.requireUnlocked(); err != nil {
		return IssuedSSHCertificate{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	resolved, authorityItem, keyItem, err := s.resolveSSHCertificateIssue(ctx, issue)
	if err != nil {
		return IssuedSSHCertificate{}, err
	}
	signer, policy, err := sshcert.ReadAuthoritySigner(authorityItem)
	if err != nil {
		return IssuedSSHCertificate{}, err
	}
	publicKey, err := sshcert.ReadItemPublicKey(keyItem)
	if err != nil {
		return IssuedSSHCertificate{}, err
	}
	now := s.config.Now()
	certificate, err := sshcert.IssueUserCertificate(signer, policy, publicKey, resolved.Request, now, nil)
	if err != nil {
		return IssuedSSHCertificate{}, err
	}
	issued := IssuedSSHCertificate{Certificate: ConvertToItemSSHCertificate(certificate)}
	issued.Certificate.AuthorityTitle = authorityItem.Overview.Title
	keyVault := s.vaultsByID[issue.KeyVaultID]
	if keyVault != nil && apitypes.CanWriteItems(keyVault.Role) {
		changed := *keyItem
		changed.Details.Fields = slices.Clone(keyItem.Details.Fields)
		if err := sshcert.AddCertificate(&changed, certificate, now); err != nil {
			return IssuedSSHCertificate{}, err
		}
		if err := s.saveSessionItem(ctx, keyVault, &changed); err != nil {
			return IssuedSSHCertificate{}, convertError(err)
		}
		s.replaceCachedItem(keyVault.ID, changed)
		keyItem, issued.IsSaved = &changed, true
	}
	issued.Key = s.describeItem(keyItem)
	return issued, nil
}

// HostCertificateIssue asks for a host certificate for HostPublicKey, an authorized_keys line such as the server's
// /etc/ssh/ssh_host_ed25519_key.pub.
type HostCertificateIssue struct {
	AuthorityVaultID string
	AuthorityItemID  string
	HostPublicKey    string
	HostNames        []string
	ValiditySeconds  int64
}

// ResolvedHostCertificateIssue is a host certificate request with its defaults, and the names the approval shows.
type ResolvedHostCertificateIssue struct {
	Issue           HostCertificateIssue
	AuthorityTitle  string
	HostFingerprint string
	Request         sshcert.HostRequest
	hostKey         ssh.PublicKey
	authorityItem   *item.Item
}

// resolveHostCertificateIssue needs s.mutex.
func (s *Service) resolveHostCertificateIssue(ctx context.Context, issue HostCertificateIssue) (ResolvedHostCertificateIssue, error) {
	_, authorityItem, err := s.findAuthority(ctx, issue.AuthorityVaultID, issue.AuthorityItemID)
	if err != nil {
		return ResolvedHostCertificateIssue{}, err
	}
	hostKey, _, _, _, err := ssh.ParseAuthorizedKey([]byte(issue.HostPublicKey))
	if err != nil {
		return ResolvedHostCertificateIssue{}, errors.New("give the host's public key, such as /etc/ssh/ssh_host_ed25519_key.pub")
	}
	request, err := sshcert.ResolveHostRequest(sshcert.HostRequest{HostNames: issue.HostNames, Validity: time.Duration(issue.ValiditySeconds) * time.Second})
	if err != nil {
		return ResolvedHostCertificateIssue{}, err
	}
	resolved := issue
	resolved.HostNames, resolved.ValiditySeconds = request.HostNames, int64(request.Validity/time.Second)
	return ResolvedHostCertificateIssue{
		Issue: resolved, AuthorityTitle: authorityItem.Overview.Title, HostFingerprint: ssh.FingerprintSHA256(hostKey), Request: request,
		hostKey: hostKey, authorityItem: authorityItem,
	}, nil
}

// ResolveHostCertificateIssue is resolveHostCertificateIssue for the command-line approval.
func ResolveHostCertificateIssue(s *Service, issue HostCertificateIssue) (ResolvedHostCertificateIssue, error) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if err := s.requireUnlocked(); err != nil {
		return ResolvedHostCertificateIssue{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return s.resolveHostCertificateIssue(ctx, issue)
}

// IssueHostCertificate signs a host certificate with a certificate authority; nothing is saved, since the host keeps it.
// It is a package function: only the command line issues host certificates.
func IssueHostCertificate(s *Service, issue HostCertificateIssue) (ItemSSHCertificate, error) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if err := s.requireUnlocked(); err != nil {
		return ItemSSHCertificate{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	resolved, err := s.resolveHostCertificateIssue(ctx, issue)
	if err != nil {
		return ItemSSHCertificate{}, err
	}
	signer, _, err := sshcert.ReadAuthoritySigner(resolved.authorityItem)
	if err != nil {
		return ItemSSHCertificate{}, err
	}
	certificate, err := sshcert.IssueHostCertificate(signer, resolved.hostKey, resolved.Request, s.config.Now(), nil)
	if err != nil {
		return ItemSSHCertificate{}, err
	}
	issued := ConvertToItemSSHCertificate(certificate)
	issued.AuthorityTitle = resolved.authorityItem.Overview.Title
	return issued, nil
}

// SSHKeyCertificates is one SSH key's current certificates, for hisar ssh cert list.
type SSHKeyCertificates struct {
	VaultID      string
	VaultName    string
	ItemID       string
	Title        string
	Fingerprint  string
	Certificates []ItemSSHCertificate
}

// ListSSHKeyCertificates lists the current certificates of every SSH key the user can open.
func ListSSHKeyCertificates(s *Service) ([]SSHKeyCertificates, error) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if err := s.requireUnlocked(); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if s.vaultsByID == nil {
		if err := s.loadVaults(ctx); err != nil {
			return nil, err
		}
	}
	keys := []SSHKeyCertificates{}
	now := s.config.Now()
	for _, vault := range s.vaultsByID {
		items, isLoaded := s.itemsByVaultID[vault.ID]
		if !isLoaded {
			read, err := s.readVaultItems(ctx, vault)
			if err != nil {
				return nil, err
			}
			items = read.Items
		}
		for index := range items {
			keyItem := &items[index]
			if !keyItem.IsCategory(item.CategorySSHKey) {
				continue
			}
			var detail ItemDetail
			describeSSHKeyItem(&detail, keyItem, now)
			if len(detail.SSHCertificates) == 0 {
				continue
			}
			s.nameCertificateAuthorities(&detail)
			keys = append(keys, SSHKeyCertificates{
				VaultID: vault.ID, VaultName: vault.Name, ItemID: keyItem.ID, Title: keyItem.Overview.Title,
				Fingerprint: keyItem.Overview.Fingerprint, Certificates: detail.SSHCertificates,
			})
		}
	}
	slices.SortFunc(keys, func(first, second SSHKeyCertificates) int {
		return strings.Compare(strings.ToLower(first.Title), strings.ToLower(second.Title))
	})
	return keys, nil
}
