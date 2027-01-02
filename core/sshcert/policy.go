package sshcert

import (
	"errors"
	"fmt"
	"net"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/tryhisar/hisar/core/item"
)

// The OpenSSH user certificate extensions (PROTOCOL.certkeys) a policy may grant.
const (
	ExtensionX11Forwarding   = "permit-X11-forwarding"
	ExtensionAgentForwarding = "permit-agent-forwarding"
	ExtensionPortForwarding  = "permit-port-forwarding"
	ExtensionPTY             = "permit-pty"
	ExtensionUserRC          = "permit-user-rc"
)

// The OpenSSH critical options a certificate may carry.
const (
	OptionForceCommand  = "force-command"
	OptionSourceAddress = "source-address"
)

const (
	// DefaultValidity is how long a user certificate lasts when neither the request nor the policy says.
	DefaultValidity = 8 * time.Hour
	// DefaultMaximumValidity is the longest user certificate a policy allows when it does not say.
	DefaultMaximumValidity = 24 * time.Hour
	// MaximumUserValidity bounds every policy: user certificates are short-lived, and revocation is their expiry.
	MaximumUserValidity = 31 * 24 * time.Hour
	// MinimumValidity is the shortest certificate Hisar issues.
	MinimumValidity = time.Minute
	// DefaultHostValidity and MaximumHostValidity bound host certificates, which servers keep in their configuration.
	DefaultHostValidity = 365 * 24 * time.Hour
	MaximumHostValidity = 5 * 365 * 24 * time.Hour
	// ValidAfterSkew backdates a certificate's start, so a server whose clock is a little behind accepts it at once.
	ValidAfterSkew = 5 * time.Minute

	maximumPrincipalCount  = 32
	maximumPrincipalLength = 256
	maximumCommandLength   = 1024
	maximumAddressCount    = 32
)

// ListExtensions returns every extension a policy may grant, in the order the apps show them.
func ListExtensions() []string {
	return []string{ExtensionPTY, ExtensionPortForwarding, ExtensionAgentForwarding, ExtensionX11Forwarding, ExtensionUserRC}
}

// ListDefaultExtensions returns what a new authority grants: a terminal, port forwarding and ~/.ssh/rc, but not agent or X11
// forwarding, which hand the server a way back to this computer.
func ListDefaultExtensions() []string {
	return []string{ExtensionPTY, ExtensionPortForwarding, ExtensionUserRC}
}

// Policy is what a certificate authority lets its users issue. A user certificate names principals from AllowedPrincipals
// or DefaultPrincipals (which are always allowed), lasts at most MaximumValidity, grants at most Extensions, and always
// carries ForceCommand and SourceAddresses when they are set. Nil Extensions are ListDefaultExtensions; an empty list
// grants none.
type Policy struct {
	DefaultPrincipals []string
	AllowedPrincipals []string
	DefaultValidity   time.Duration
	MaximumValidity   time.Duration
	Extensions        []string
	ForceCommand      string
	SourceAddresses   []string
}

// NewPolicy is a new authority's policy for principals: 8-hour certificates, at most 24 hours, with the default extensions.
func NewPolicy(principals []string) Policy {
	return Policy{DefaultPrincipals: principals, DefaultValidity: DefaultValidity, MaximumValidity: DefaultMaximumValidity, Extensions: ListDefaultExtensions()}
}

var (
	ErrNotAuthority = errors.New("this SSH key is not a certificate authority")
	ErrNoPrincipal  = errors.New("name at least one principal (a user name on the servers)")
)

// Normalize trims the policy, fills in the default validities, drops repeats and checks it.
func (policy Policy) Normalize() (Policy, error) {
	var err error
	if policy.DefaultPrincipals, err = normalizePrincipals(policy.DefaultPrincipals); err != nil {
		return Policy{}, err
	}
	if policy.AllowedPrincipals, err = normalizePrincipals(policy.AllowedPrincipals); err != nil {
		return Policy{}, err
	}
	if len(policy.DefaultPrincipals) == 0 && len(policy.AllowedPrincipals) == 0 {
		return Policy{}, ErrNoPrincipal
	}
	if policy.DefaultValidity == 0 {
		policy.DefaultValidity = DefaultValidity
	}
	if policy.MaximumValidity == 0 {
		policy.MaximumValidity = max(DefaultMaximumValidity, policy.DefaultValidity)
	}
	if policy.MaximumValidity < MinimumValidity || policy.MaximumValidity > MaximumUserValidity {
		return Policy{}, fmt.Errorf("the longest validity must be between 1 minute and %s", FormatValidity(MaximumUserValidity))
	}
	if policy.DefaultValidity < MinimumValidity || policy.DefaultValidity > policy.MaximumValidity {
		return Policy{}, errors.New("the default validity must be between 1 minute and the longest validity")
	}
	if policy.Extensions == nil {
		policy.Extensions = ListDefaultExtensions()
	}
	if policy.Extensions, err = normalizeExtensions(policy.Extensions); err != nil {
		return Policy{}, err
	}
	if policy.ForceCommand, err = normalizeCommand(policy.ForceCommand); err != nil {
		return Policy{}, err
	}
	if policy.SourceAddresses, err = normalizeAddresses(policy.SourceAddresses); err != nil {
		return Policy{}, err
	}
	return policy, nil
}

// ListAllowedPrincipals returns the principals a certificate may name: the default ones, then the other allowed ones.
func (policy Policy) ListAllowedPrincipals() []string {
	principals := slices.Clone(policy.DefaultPrincipals)
	for _, principal := range policy.AllowedPrincipals {
		if !slices.Contains(principals, principal) {
			principals = append(principals, principal)
		}
	}
	return principals
}

// ReadPolicy returns the policy of an ssh-key item that is a certificate authority; ErrNotAuthority for any other item.
func ReadPolicy(vaultItem *item.Item) (Policy, error) {
	record, isAuthority, _ := item.ReadCertificateAuthority(vaultItem)
	if !isAuthority {
		return Policy{}, ErrNotAuthority
	}
	policy := Policy{
		DefaultPrincipals: splitList(record.DefaultPrincipals),
		AllowedPrincipals: splitList(record.AllowedPrincipals),
		Extensions:        splitList(record.Extensions),
		ForceCommand:      record.ForceCommand,
		SourceAddresses:   splitList(record.SourceAddresses),
	}
	var err error
	if policy.DefaultValidity, err = parseStoredValidity(record.DefaultValidity); err != nil {
		return Policy{}, fmt.Errorf("the authority's default validity: %w", err)
	}
	if policy.MaximumValidity, err = parseStoredValidity(record.MaximumValidity); err != nil {
		return Policy{}, fmt.Errorf("the authority's longest validity: %w", err)
	}
	return policy.Normalize()
}

// WritePolicy makes an ssh-key item a certificate authority with policy, or stops it being one when policy is nil.
func WritePolicy(vaultItem *item.Item, policy *Policy) error {
	if !vaultItem.IsCategory(item.CategorySSHKey) {
		return errors.New("only an SSH key can be a certificate authority")
	}
	if policy == nil {
		item.WriteCertificateAuthority(vaultItem, nil)
		return nil
	}
	normalized, err := policy.Normalize()
	if err != nil {
		return err
	}
	item.WriteCertificateAuthority(vaultItem, &item.CertificateAuthority{
		DefaultPrincipals: strings.Join(normalized.DefaultPrincipals, ", "),
		AllowedPrincipals: strings.Join(normalized.AllowedPrincipals, ", "),
		DefaultValidity:   formatStoredValidity(normalized.DefaultValidity),
		MaximumValidity:   formatStoredValidity(normalized.MaximumValidity),
		Extensions:        strings.Join(normalized.Extensions, ", "),
		ForceCommand:      normalized.ForceCommand,
		SourceAddresses:   strings.Join(normalized.SourceAddresses, ", "),
	})
	return nil
}

func splitList(text string) []string {
	values := []string{}
	for value := range strings.SplitSeq(text, ",") {
		if value = strings.TrimSpace(value); value != "" {
			values = append(values, value)
		}
	}
	return values
}

func parseStoredValidity(text string) (time.Duration, error) {
	if strings.TrimSpace(text) == "" {
		return 0, nil
	}
	return ParseValidity(text)
}

// formatStoredValidity writes whole days as 7d, whole hours as 8h and anything else as Go writes it.
func formatStoredValidity(validity time.Duration) string {
	switch {
	case validity%(24*time.Hour) == 0:
		return strconv.FormatInt(int64(validity/(24*time.Hour)), 10) + "d"
	case validity%time.Hour == 0:
		return strconv.FormatInt(int64(validity/time.Hour), 10) + "h"
	case validity%time.Minute == 0:
		return strconv.FormatInt(int64(validity/time.Minute), 10) + "m"
	}
	return validity.String()
}

// ParseValidity reads a validity such as 30m, 8h, 7d or 2w, or any Go duration (1h30m).
func ParseValidity(text string) (time.Duration, error) {
	text = strings.TrimSpace(text)
	for suffix, unit := range map[string]time.Duration{"d": 24 * time.Hour, "w": 7 * 24 * time.Hour} {
		if number, isUnit := strings.CutSuffix(text, suffix); isUnit {
			count, err := strconv.Atoi(number)
			if err != nil || count <= 0 {
				return 0, fmt.Errorf("%q is not a validity such as 8h, 7d or 2w", text)
			}
			return time.Duration(count) * unit, nil
		}
	}
	validity, err := time.ParseDuration(text)
	if err != nil || validity <= 0 {
		return 0, fmt.Errorf("%q is not a validity such as 30m, 8h, 7d or 2w", text)
	}
	return validity, nil
}

// FormatValidity says a validity in words: "8 hours", "30 minutes", "7 days", "1 hour 30 minutes".
func FormatValidity(validity time.Duration) string {
	validity = validity.Round(time.Minute)
	if validity >= 24*time.Hour && validity%(24*time.Hour) == 0 {
		return countUnit(int64(validity/(24*time.Hour)), "day")
	}
	if validity < time.Hour {
		return countUnit(int64(validity/time.Minute), "minute")
	}
	hours := int64(validity / time.Hour)
	minutes := int64(validity % time.Hour / time.Minute)
	if minutes == 0 {
		return countUnit(hours, "hour")
	}
	return countUnit(hours, "hour") + " " + countUnit(minutes, "minute")
}

func countUnit(count int64, unit string) string {
	if count == 1 {
		return "1 " + unit
	}
	return strconv.FormatInt(count, 10) + " " + unit + "s"
}

// normalizePrincipals trims and drops repeats; a principal is a user name or host name, so it has no spaces, commas or
// control characters.
func normalizePrincipals(principals []string) ([]string, error) {
	normalized := []string{}
	for _, principal := range principals {
		principal = strings.TrimSpace(principal)
		if principal == "" || slices.Contains(normalized, principal) {
			continue
		}
		if len(principal) > maximumPrincipalLength || strings.ContainsFunc(principal, func(character rune) bool {
			return character == ',' || unicode.IsSpace(character) || unicode.IsControl(character)
		}) {
			return nil, fmt.Errorf("%q is not a principal: use a user or host name without spaces or commas", principal)
		}
		normalized = append(normalized, principal)
	}
	if len(normalized) > maximumPrincipalCount {
		return nil, fmt.Errorf("name at most %d principals", maximumPrincipalCount)
	}
	return normalized, nil
}

// normalizeExtensions keeps the known extensions in ListExtensions order; nil stays nil (the policy's, in a request).
func normalizeExtensions(extensions []string) ([]string, error) {
	if extensions == nil {
		return nil, nil
	}
	wanted := map[string]bool{}
	for _, extension := range extensions {
		extension = strings.TrimSpace(extension)
		if extension == "" {
			continue
		}
		if !slices.Contains(ListExtensions(), extension) {
			return nil, fmt.Errorf("%q is not an extension; use %s", extension, strings.Join(ListExtensions(), ", "))
		}
		wanted[extension] = true
	}
	normalized := []string{}
	for _, extension := range ListExtensions() {
		if wanted[extension] {
			normalized = append(normalized, extension)
		}
	}
	return normalized, nil
}

func normalizeCommand(command string) (string, error) {
	command = strings.TrimSpace(command)
	if len(command) > maximumCommandLength || strings.ContainsFunc(command, unicode.IsControl) {
		return "", errors.New("the forced command must be one line of at most 1024 characters")
	}
	return command, nil
}

// normalizeAddresses checks each source address: an IP address or a CIDR range, as sshd's source-address takes them.
func normalizeAddresses(addresses []string) ([]string, error) {
	normalized := []string{}
	for _, address := range addresses {
		address = strings.TrimSpace(address)
		if address == "" || slices.Contains(normalized, address) {
			continue
		}
		if _, _, err := net.ParseCIDR(address); err != nil && net.ParseIP(address) == nil {
			return nil, fmt.Errorf("%q is not an IP address or a CIDR range such as 10.0.0.0/8", address)
		}
		normalized = append(normalized, address)
	}
	if len(normalized) > maximumAddressCount {
		return nil, fmt.Errorf("name at most %d source addresses", maximumAddressCount)
	}
	return normalized, nil
}
