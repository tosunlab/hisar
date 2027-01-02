package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/tryhisar/hisar/core/apitypes"
	"github.com/tryhisar/hisar/core/app"
	"github.com/tryhisar/hisar/core/cliprotocol"
	"github.com/tryhisar/hisar/core/item"
	"github.com/tryhisar/hisar/core/sshcert"
	"github.com/tryhisar/hisar/core/sshkey"
	"golang.org/x/crypto/ssh"
)

const sshUsage = "ca create <title> | ca set|show|trust-line|remove <ca> | ca list | cert issue <key> --ca <ca> | cert list | host-cert issue <host-key.pub> --ca <ca> --host <name>"

// runSSH is hisar ssh: SSH certificate authorities (docs/docs/security/ssh-agent.md#ssh-certificates). Issuing asks in the app every time.
func runSSH(ctx context.Context, access backend, flags *flag.FlagSet, args []string) error {
	if len(args) < 2 {
		return errUsage
	}
	group, action, args := args[0], args[1], args[2:]
	switch group + " " + action {
	case "ca create":
		return runCreateSSHAuthority(ctx, access, flags, args)
	case "ca set":
		return runSetSSHAuthority(ctx, access, flags, args)
	case "ca list", "ca ls":
		if positionals, err := parse(flags, args); err != nil || len(positionals) != 0 {
			return cmpError(err, errUsage)
		}
		return listSSHAuthorities(ctx, access)
	case "ca show":
		authority, err := findSSHAuthorityArgument(ctx, access, flags, args)
		if err != nil {
			return err
		}
		printSSHAuthority(os.Stdout, authority)
		return nil
	case "ca trust-line":
		hostPattern := flags.String("hosts", "", "print the known_hosts @cert-authority line for these hosts (e.g. '*.example.com') instead")
		authority, err := findSSHAuthorityArgument(ctx, access, flags, args)
		if err != nil {
			return err
		}
		return printSSHTrustLine(authority, *hostPattern, isFlagSet(flags, "hosts"))
	case "ca remove", "ca rm":
		authority, err := findSSHAuthorityArgument(ctx, access, flags, args)
		if err != nil {
			return err
		}
		if err := access.removeSSHAuthority(ctx, authority.VaultID, authority.ItemID); err != nil {
			return err
		}
		fmt.Fprintf(standardError(), "%s is a plain SSH key again. Certificates it issued stay valid until they expire.\n", authority.Title)
		return nil
	case "cert issue":
		return runIssueSSHCertificate(ctx, access, flags, args)
	case "cert list", "cert ls":
		if positionals, err := parse(flags, args); err != nil || len(positionals) != 0 {
			return cmpError(err, errUsage)
		}
		return listSSHCertificates(ctx, access)
	case "host-cert issue":
		return runIssueSSHHostCertificate(ctx, access, flags, args)
	}
	return errUsage
}

func cmpError(err, fallback error) error {
	if err != nil {
		return err
	}
	return fallback
}

func isFlagSet(flags *flag.FlagSet, name string) bool {
	isSet := false
	flags.Visit(func(visited *flag.Flag) { isSet = isSet || visited.Name == name })
	return isSet
}

// policyFlags are the flags that shape a certificate authority's policy.
type policyFlags struct {
	principals      repeatedFlag
	allowed         repeatedFlag
	validity        *string
	maximum         *string
	extensions      repeatedFlag
	noExtensions    *bool
	forceCommand    *string
	sourceAddresses repeatedFlag
}

func addPolicyFlags(flags *flag.FlagSet) *policyFlags {
	policy := &policyFlags{}
	flags.Var(&policy.principals, "principal", "a principal certificates name by default, such as a user name on the servers (repeatable)")
	flags.Var(&policy.allowed, "allow", "another principal a certificate may ask for (repeatable)")
	policy.validity = flags.String("valid", "", "how long a certificate lasts by default (default 8h)")
	policy.maximum = flags.String("max-valid", "", "the longest a certificate may last (default 24h, at most 31d)")
	flags.Var(&policy.extensions, "extension", "grant this extension: "+strings.Join(sshcert.ListExtensions(), ", ")+" (repeatable; default permit-pty, permit-port-forwarding, permit-user-rc)")
	policy.noExtensions = flags.Bool("no-extensions", false, "grant no extension: no terminal, forwarding or ~/.ssh/rc")
	policy.forceCommand = flags.String("force-command", "", "the only command certificates may run")
	flags.Var(&policy.sourceAddresses, "source-address", "an address or CIDR range certificates may sign in from (repeatable)")
	return policy
}

// apply changes policy by the flags that were given.
func (policy *policyFlags) apply(flags *flag.FlagSet, target *cliprotocol.SSHAuthorityPolicy) error {
	if isFlagSet(flags, "principal") {
		target.DefaultPrincipals = policy.principals
	}
	if isFlagSet(flags, "allow") {
		target.AllowedPrincipals = policy.allowed
	}
	for name, seconds := range map[string]*int64{"valid": &target.DefaultValiditySeconds, "max-valid": &target.MaximumValiditySeconds} {
		if !isFlagSet(flags, name) {
			continue
		}
		text := *policy.validity
		if name == "max-valid" {
			text = *policy.maximum
		}
		validity, err := sshcert.ParseValidity(text)
		if err != nil {
			return fmt.Errorf("--%s: %w", name, err)
		}
		*seconds = int64(validity / time.Second)
	}
	switch {
	case *policy.noExtensions && len(policy.extensions) > 0:
		return errors.New("use either --extension or --no-extensions")
	case *policy.noExtensions:
		target.Extensions = []string{}
	case len(policy.extensions) > 0:
		target.Extensions = policy.extensions
	}
	if isFlagSet(flags, "force-command") {
		target.ForceCommand = *policy.forceCommand
	}
	if isFlagSet(flags, "source-address") {
		target.SourceAddresses = policy.sourceAddresses
	}
	return nil
}

func runCreateSSHAuthority(ctx context.Context, access backend, flags *flag.FlagSet, args []string) error {
	vaultName := addVaultFlag(flags)
	keyType := flags.String("type", "ed25519", "the authority's key type: ed25519 or rsa")
	policy := addPolicyFlags(flags)
	positionals, err := parse(flags, args)
	if err != nil {
		return err
	}
	if len(positionals) != 1 {
		return errUsage
	}
	change := cliprotocol.SSHAuthorityChange{KeyType: *keyType}
	if err := policy.apply(flags, &change.Policy); err != nil {
		return err
	}
	vault, err := findVaultByNameOrID(ctx, access, *vaultName)
	if err != nil {
		return err
	}
	authority, err := access.saveSSHAuthority(ctx, cliprotocol.TypeCreateSSHAuthority, vault.ID, "", positionals[0], change)
	if err != nil {
		return err
	}
	fmt.Fprintf(standardError(), "Created the certificate authority %s in %s. Everyone who may edit %s can issue certificates with it.\n"+
		"Put this line in the file sshd_config's TrustedUserCAKeys names on your servers:\n", authority.Title, authority.VaultName, authority.VaultName)
	_, err = fmt.Fprintln(os.Stdout, authority.TrustedUserCAKeysLine)
	return err
}

func runSetSSHAuthority(ctx context.Context, access backend, flags *flag.FlagSet, args []string) error {
	policy := addPolicyFlags(flags)
	vaultName := flags.String("v", "", "vault name or ID of the key (default: every vault)")
	positionals, err := parse(flags, args)
	if err != nil {
		return err
	}
	if len(positionals) != 1 {
		return errUsage
	}
	authorities, err := access.listSSHAuthorities(ctx)
	if err != nil {
		return err
	}
	change := cliprotocol.SSHAuthorityChange{}
	var vaultID, itemID string
	if authority, err := selectSSHAuthority(authorities, positionals[0], *vaultName); err == nil {
		vaultID, itemID, change.Policy = authority.VaultID, authority.ItemID, authority.Policy
	} else {
		// Not an authority yet: an SSH key becomes one.
		vault, key, keyErr := findBackendItem(ctx, access, cmpString(*vaultName, "Personal"), positionals[0])
		if keyErr != nil {
			return keyErr
		}
		if !key.IsCategory(item.CategorySSHKey) {
			return fmt.Errorf("%s is not an SSH key", key.Overview.Title)
		}
		vaultID, itemID = vault.ID, key.ID
	}
	if err := policy.apply(flags, &change.Policy); err != nil {
		return err
	}
	authority, err := access.saveSSHAuthority(ctx, cliprotocol.TypeSetSSHAuthority, vaultID, itemID, "", change)
	if err != nil {
		return err
	}
	fmt.Fprintf(standardError(), "Saved the certificate authority %s.\n", authority.Title)
	printSSHAuthority(os.Stdout, authority)
	return nil
}

func cmpString(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

func findSSHAuthorityArgument(ctx context.Context, access backend, flags *flag.FlagSet, args []string) (cliprotocol.SSHAuthority, error) {
	vaultName := flags.String("v", "", "vault name or ID of the authority (default: every vault)")
	positionals, err := parse(flags, args)
	if err != nil {
		return cliprotocol.SSHAuthority{}, err
	}
	if len(positionals) != 1 {
		return cliprotocol.SSHAuthority{}, errUsage
	}
	authorities, err := access.listSSHAuthorities(ctx)
	if err != nil {
		return cliprotocol.SSHAuthority{}, err
	}
	return selectSSHAuthority(authorities, positionals[0], *vaultName)
}

// selectSSHAuthority finds an authority by item ID, else by title ignoring case, in the vault named if one is.
func selectSSHAuthority(authorities []cliprotocol.SSHAuthority, query, vaultName string) (cliprotocol.SSHAuthority, error) {
	matches := []cliprotocol.SSHAuthority{}
	for _, authority := range authorities {
		if vaultName != "" && authority.VaultID != vaultName && !strings.EqualFold(authority.VaultName, vaultName) {
			continue
		}
		if authority.ItemID == query {
			return authority, nil
		}
		if strings.EqualFold(authority.Title, query) {
			matches = append(matches, authority)
		}
	}
	switch len(matches) {
	case 0:
		return cliprotocol.SSHAuthority{}, fmt.Errorf("no certificate authority is named %q; hisar ssh ca list lists them", query)
	case 1:
		return matches[0], nil
	}
	choices := []string{}
	for _, match := range matches {
		choices = append(choices, fmt.Sprintf("%s in %s", match.ItemID, match.VaultName))
	}
	return cliprotocol.SSHAuthority{}, fmt.Errorf("%d certificate authorities are named %q; use an ID or -v vault: %s", len(matches), query, strings.Join(choices, ", "))
}

func listSSHAuthorities(ctx context.Context, access backend) error {
	authorities, err := access.listSSHAuthorities(ctx)
	if err != nil {
		return err
	}
	if len(authorities) == 0 {
		fmt.Fprintln(standardError(), "No certificate authorities. hisar ssh ca create <title> --principal <user> makes one.")
		return nil
	}
	for _, authority := range authorities {
		issuing := "can issue"
		if !authority.CanIssue {
			issuing = "can't issue (only editors of its vault can)"
		}
		fmt.Printf("%s  %s  %s  %s  %s\n", authority.ItemID, authority.Title, authority.VaultName, authority.Fingerprint, issuing)
	}
	return nil
}

func printSSHAuthority(output io.Writer, authority cliprotocol.SSHAuthority) {
	fmt.Fprintf(output, "Certificate authority  %s\nVault                  %s\nFingerprint            %s\n", authority.Title, authority.VaultName, authority.Fingerprint)
	if authority.PolicyError != "" {
		fmt.Fprintf(output, "Policy                 can't be read: %s\n", authority.PolicyError)
	} else {
		policy := authority.Policy
		fmt.Fprintf(output, "Default principals     %s\n", describeList(policy.DefaultPrincipals))
		fmt.Fprintf(output, "Allowed principals     %s\n", describeList(policy.AllowedPrincipals))
		fmt.Fprintf(output, "Validity               %s by default, at most %s\n",
			sshcert.FormatValidity(time.Duration(policy.DefaultValiditySeconds)*time.Second), sshcert.FormatValidity(time.Duration(policy.MaximumValiditySeconds)*time.Second))
		fmt.Fprintf(output, "Extensions             %s\n", describeList(policy.Extensions))
		if policy.ForceCommand != "" {
			fmt.Fprintf(output, "Force command          %s\n", policy.ForceCommand)
		}
		if len(policy.SourceAddresses) > 0 {
			fmt.Fprintf(output, "Source addresses       %s\n", strings.Join(policy.SourceAddresses, ", "))
		}
	}
	fmt.Fprintf(output, "TrustedUserCAKeys      %s\nknown_hosts            %s\n", authority.TrustedUserCAKeysLine, authority.KnownHostsLine)
}

func describeList(values []string) string {
	if len(values) == 0 {
		return "none"
	}
	return strings.Join(values, ", ")
}

// printSSHTrustLine prints the TrustedUserCAKeys line, or with --hosts the known_hosts @cert-authority line.
func printSSHTrustLine(authority cliprotocol.SSHAuthority, hostPattern string, isKnownHosts bool) error {
	line := authority.TrustedUserCAKeysLine
	if isKnownHosts {
		line = "@cert-authority " + cmpString(strings.Join(strings.Fields(hostPattern), ","), "*") + " " + line
	}
	_, err := fmt.Fprintln(os.Stdout, line)
	return err
}

func runIssueSSHCertificate(ctx context.Context, access backend, flags *flag.FlagSet, args []string) error {
	vaultName := addVaultFlag(flags)
	authorityName := flags.String("ca", "", "the certificate authority that signs (required)")
	authorityVault := flags.String("ca-vault", "", "the vault of the certificate authority, when two have its name")
	principals := repeatedFlag{}
	flags.Var(&principals, "principal", "a principal (user name on the servers) the certificate names (repeatable; default: the authority's)")
	validity := flags.String("valid", "", "how long the certificate lasts, such as 30m, 8h or 1d (default: the authority's, usually 8h)")
	extensions := repeatedFlag{}
	flags.Var(&extensions, "extension", "grant only these of the authority's extensions (repeatable)")
	noExtensions := flags.Bool("no-extensions", false, "grant no extension: no terminal, forwarding or ~/.ssh/rc")
	forceCommand := flags.String("force-command", "", "the only command the certificate may run")
	sourceAddresses := repeatedFlag{}
	flags.Var(&sourceAddresses, "source-address", "an address or CIDR range the certificate may sign in from (repeatable)")
	outputPath := flags.String("o", "", "also write the certificate to this new file, such as ~/.ssh/id_ed25519-cert.pub")
	positionals, err := parse(flags, args)
	if err != nil {
		return err
	}
	if len(positionals) != 1 || *authorityName == "" {
		return errUsage
	}
	if *outputPath != "" {
		if err := refuseExistingOutput(*outputPath); err != nil {
			return err
		}
	}
	change := cliprotocol.SSHCertificateChange{Principals: principals, ForceCommand: *forceCommand, SourceAddresses: sourceAddresses}
	if *validity != "" {
		duration, err := sshcert.ParseValidity(*validity)
		if err != nil {
			return fmt.Errorf("--valid: %w", err)
		}
		change.ValiditySeconds = int64(duration / time.Second)
	}
	switch {
	case *noExtensions && len(extensions) > 0:
		return errors.New("use either --extension or --no-extensions")
	case *noExtensions:
		change.Extensions = []string{}
	case len(extensions) > 0:
		change.Extensions = extensions
	}
	authorities, err := access.listSSHAuthorities(ctx)
	if err != nil {
		return err
	}
	authority, err := selectSSHAuthority(authorities, *authorityName, *authorityVault)
	if err != nil {
		return err
	}
	if !authority.CanIssue {
		return fmt.Errorf("only members who may edit %s can issue certificates with %s", authority.VaultName, authority.Title)
	}
	vault, key, err := findBackendItem(ctx, access, *vaultName, positionals[0])
	if err != nil {
		return err
	}
	if !key.IsCategory(item.CategorySSHKey) {
		return fmt.Errorf("%s is not an SSH key", key.Overview.Title)
	}
	change.AuthorityVaultID, change.AuthorityItemID, change.KeyVaultID, change.KeyItemID = authority.VaultID, authority.ItemID, vault.ID, key.ID
	certificate, err := access.issueSSHCertificate(ctx, false, change)
	if err != nil {
		return err
	}
	where := "Hisar's SSH agent offers it with the key until it expires."
	if !certificate.IsSaved {
		where = fmt.Sprintf("It is not saved: you may not edit %s. Keep the certificate below beside the public key.", vault.Name)
	}
	fmt.Fprintf(standardError(), "Issued a certificate for %s as %s, valid until %s, signed by %s. %s\n",
		key.Overview.Title, strings.Join(certificate.Principals, ", "), formatCertificateTime(certificate.ValidBefore), authority.Title, where)
	return writeCertificate(certificate.Text, *outputPath)
}

func writeCertificate(text, outputPath string) error {
	if outputPath != "" {
		file, err := os.OpenFile(outputPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err != nil {
			return fmt.Errorf("could not create %s: %w", outputPath, err)
		}
		if err := finishNewFile(outputPath, []byte(text+"\n"), file); err != nil {
			return err
		}
		fmt.Fprintf(standardError(), "Wrote %s.\n", outputPath)
	}
	_, err := fmt.Fprintln(os.Stdout, text)
	return err
}

func formatCertificateTime(text string) string {
	parsed, err := time.Parse(time.RFC3339, text)
	if err != nil {
		return text
	}
	return parsed.Local().Format("2006-01-02 15:04")
}

func runIssueSSHHostCertificate(ctx context.Context, access backend, flags *flag.FlagSet, args []string) error {
	authorityName := flags.String("ca", "", "the certificate authority that signs (required)")
	authorityVault := flags.String("ca-vault", "", "the vault of the certificate authority, when two have its name")
	hostNames := repeatedFlag{}
	flags.Var(&hostNames, "host", "a name clients reach the server by (repeatable, at least one)")
	validity := flags.String("valid", "", "how long the certificate lasts, such as 90d or 52w (default 365d, at most 5 years)")
	outputPath := flags.String("o", "", "also write the certificate to this new file, such as ssh_host_ed25519_key-cert.pub")
	positionals, err := parse(flags, args)
	if err != nil {
		return err
	}
	if len(positionals) != 1 || *authorityName == "" || len(hostNames) == 0 {
		return errUsage
	}
	if *outputPath != "" {
		if err := refuseExistingOutput(*outputPath); err != nil {
			return err
		}
	}
	var hostKey []byte
	if positionals[0] == "-" {
		hostKey, err = io.ReadAll(io.LimitReader(os.Stdin, 64<<10))
	} else {
		hostKey, err = os.ReadFile(positionals[0])
	}
	if err != nil {
		return fmt.Errorf("could not read the host's public key: %w", err)
	}
	change := cliprotocol.SSHCertificateChange{HostPublicKey: strings.TrimSpace(string(hostKey)), HostNames: hostNames}
	if *validity != "" {
		duration, err := sshcert.ParseValidity(*validity)
		if err != nil {
			return fmt.Errorf("--valid: %w", err)
		}
		change.ValiditySeconds = int64(duration / time.Second)
	}
	authorities, err := access.listSSHAuthorities(ctx)
	if err != nil {
		return err
	}
	authority, err := selectSSHAuthority(authorities, *authorityName, *authorityVault)
	if err != nil {
		return err
	}
	change.AuthorityVaultID, change.AuthorityItemID = authority.VaultID, authority.ItemID
	certificate, err := access.issueSSHCertificate(ctx, true, change)
	if err != nil {
		return err
	}
	fmt.Fprintf(standardError(), "Issued a host certificate for %s, valid until %s, signed by %s.\n"+
		"Put it beside the host key and add HostCertificate <path> to sshd_config; clients trust it with: hisar ssh ca trust-line %q --hosts '<pattern>'\n",
		strings.Join(certificate.Principals, ", "), formatCertificateTime(certificate.ValidBefore), authority.Title, authority.Title)
	return writeCertificate(certificate.Text, *outputPath)
}

func listSSHCertificates(ctx context.Context, access backend) error {
	certificates, err := access.listSSHCertificates(ctx)
	if err != nil {
		return err
	}
	if len(certificates) == 0 {
		fmt.Fprintln(standardError(), "No current certificates. hisar ssh cert issue <key> --ca <ca> issues one.")
		return nil
	}
	for _, certificate := range certificates {
		authority := cmpString(certificate.AuthorityTitle, certificate.AuthorityFingerprint)
		fmt.Printf("%s  %s  as %s  until %s  by %s  serial %s\n", certificate.KeyTitle, certificate.KeyVaultName, strings.Join(certificate.Principals, ","),
			formatCertificateTime(certificate.ValidBefore), authority, certificate.Serial)
	}
	return nil
}

// The app backend: every request needs FeatureSSHCertificates.

var errSSHCertificatesNeedNewerApp = errors.New("this version of the Hisar app does not know SSH certificates; update the Hisar app, or run hisar with --standalone")

func (access appBackend) callSSHCertificate(ctx context.Context, request cliprotocol.Request, result any) error {
	if !access.client.hello.HasFeature(cliprotocol.FeatureSSHCertificates) {
		return errSSHCertificatesNeedNewerApp
	}
	return access.client.call(ctx, request, result)
}

func (access appBackend) listSSHAuthorities(ctx context.Context) ([]cliprotocol.SSHAuthority, error) {
	var result cliprotocol.SSHAuthorityListResult
	err := access.callSSHCertificate(ctx, cliprotocol.Request{Type: cliprotocol.TypeListSSHAuthority}, &result)
	return result.Authorities, err
}

func (access appBackend) saveSSHAuthority(ctx context.Context, requestType, vaultID, itemID, name string, change cliprotocol.SSHAuthorityChange) (cliprotocol.SSHAuthority, error) {
	var result cliprotocol.SSHAuthority
	err := access.callSSHCertificate(ctx, cliprotocol.Request{Type: requestType, VaultID: vaultID, ItemID: itemID, Name: name, SSHAuthority: &change}, &result)
	return result, err
}

func (access appBackend) removeSSHAuthority(ctx context.Context, vaultID, itemID string) error {
	return access.callSSHCertificate(ctx, cliprotocol.Request{Type: cliprotocol.TypeRemoveSSHAuthority, VaultID: vaultID, ItemID: itemID}, nil)
}

func (access appBackend) issueSSHCertificate(ctx context.Context, isHost bool, change cliprotocol.SSHCertificateChange) (cliprotocol.SSHCertificate, error) {
	requestType := cliprotocol.TypeIssueSSHCertificate
	if isHost {
		requestType = cliprotocol.TypeIssueSSHHostCertificate
	}
	var result cliprotocol.SSHCertificate
	err := access.callSSHCertificate(ctx, cliprotocol.Request{Type: requestType, SSHCertificate: &change}, &result)
	return result, err
}

func (access appBackend) listSSHCertificates(ctx context.Context) ([]cliprotocol.SSHCertificate, error) {
	var result cliprotocol.SSHCertificateListResult
	err := access.callSSHCertificate(ctx, cliprotocol.Request{Type: cliprotocol.TypeListSSHCertificate}, &result)
	return result.Certificates, err
}

// The standalone backend signs with the authority's key here, as the app does; there is no app to ask, as for every
// standalone command.

// listSSHAuthorityItems returns every vault's items that are certificate authorities.
func (access *standaloneBackend) listSSHAuthorities(ctx context.Context) ([]cliprotocol.SSHAuthority, error) {
	if err := access.loadVaults(ctx); err != nil {
		return nil, err
	}
	authorities := []cliprotocol.SSHAuthority{}
	for _, vault := range access.vaultsByID {
		items, err := access.listItems(ctx, vault.ID)
		if err != nil {
			return nil, err
		}
		for index := range items {
			if summary, isAuthority := app.DescribeSSHCertificateAuthority(vault, &items[index]); isAuthority {
				authorities = append(authorities, app.ConvertToCommandLineSSHAuthority(summary))
			}
		}
	}
	slices.SortFunc(authorities, func(first, second cliprotocol.SSHAuthority) int {
		return strings.Compare(strings.ToLower(first.Title), strings.ToLower(second.Title))
	})
	return authorities, nil
}

func (access *standaloneBackend) saveSSHAuthority(ctx context.Context, requestType, vaultID, itemID, name string, change cliprotocol.SSHAuthorityChange) (cliprotocol.SSHAuthority, error) {
	vault, err := access.findVault(ctx, vaultID)
	if err != nil {
		return cliprotocol.SSHAuthority{}, err
	}
	if !apitypes.CanWriteItems(vault.Role) {
		return cliprotocol.SSHAuthority{}, fmt.Errorf("only members who may edit %s can change its certificate authorities", vault.Name)
	}
	policy := app.ConvertFromSSHCertificatePolicy(app.ConvertFromCommandLineSSHPolicy(change.Policy))
	var authorityItem item.Item
	if requestType == cliprotocol.TypeCreateSSHAuthority {
		name = strings.TrimSpace(name)
		if name == "" {
			return cliprotocol.SSHAuthority{}, errors.New("enter a title")
		}
		var material *sshkey.KeyMaterial
		switch strings.ToLower(change.KeyType) {
		case "", "ed25519":
			material, err = sshkey.GenerateEd25519Key(name)
		case "rsa":
			material, err = sshkey.GenerateRSAKey(sshkey.DefaultRSABits, name)
		default:
			return cliprotocol.SSHAuthority{}, errors.New("choose an Ed25519 or RSA key")
		}
		if err != nil {
			return cliprotocol.SSHAuthority{}, err
		}
		authorityItem = item.Item{
			Overview: item.Overview{Title: name, Category: item.CategorySSHKey, PublicKey: material.AuthorizedKey, Fingerprint: material.Fingerprint, KeyType: material.KeyType},
			Details:  item.Details{PrivateKey: string(material.PrivateKeyPEM)},
		}
	} else {
		stored, err := access.getItem(ctx, vaultID, itemID)
		if err != nil {
			return cliprotocol.SSHAuthority{}, err
		}
		authorityItem = *stored
		authorityItem.Details.Fields = slices.Clone(stored.Details.Fields)
	}
	if err := sshcert.WritePolicy(&authorityItem, &policy); err != nil {
		return cliprotocol.SSHAuthority{}, err
	}
	if err := access.saveItem(ctx, vaultID, &authorityItem); err != nil {
		return cliprotocol.SSHAuthority{}, err
	}
	summary, _ := app.DescribeSSHCertificateAuthority(vault, &authorityItem)
	return app.ConvertToCommandLineSSHAuthority(summary), nil
}

func (access *standaloneBackend) removeSSHAuthority(ctx context.Context, vaultID, itemID string) error {
	stored, err := access.getItem(ctx, vaultID, itemID)
	if err != nil {
		return err
	}
	changed := *stored
	changed.Details.Fields = slices.Clone(stored.Details.Fields)
	if err := sshcert.WritePolicy(&changed, nil); err != nil {
		return err
	}
	return access.saveItem(ctx, vaultID, &changed)
}

func (access *standaloneBackend) issueSSHCertificate(ctx context.Context, isHost bool, change cliprotocol.SSHCertificateChange) (cliprotocol.SSHCertificate, error) {
	authorityVault, err := access.findVault(ctx, change.AuthorityVaultID)
	if err != nil {
		return cliprotocol.SSHCertificate{}, err
	}
	authorityItem, err := access.getItem(ctx, change.AuthorityVaultID, change.AuthorityItemID)
	if err != nil {
		return cliprotocol.SSHCertificate{}, err
	}
	if !apitypes.CanWriteItems(authorityVault.Role) {
		return cliprotocol.SSHCertificate{}, fmt.Errorf("only members who may edit %s can issue certificates with %s", authorityVault.Name, authorityItem.Overview.Title)
	}
	signer, policy, err := sshcert.ReadAuthoritySigner(authorityItem)
	if err != nil {
		return cliprotocol.SSHCertificate{}, err
	}
	now := time.Now()
	if isHost {
		hostKey, _, _, _, err := ssh.ParseAuthorizedKey([]byte(change.HostPublicKey))
		if err != nil {
			return cliprotocol.SSHCertificate{}, errors.New("give the host's public key, such as /etc/ssh/ssh_host_ed25519_key.pub")
		}
		certificate, err := sshcert.IssueHostCertificate(signer, hostKey, sshcert.HostRequest{HostNames: change.HostNames, Validity: time.Duration(change.ValiditySeconds) * time.Second}, now, nil)
		if err != nil {
			return cliprotocol.SSHCertificate{}, err
		}
		issued := app.ConvertToCommandLineSSHCertificate(app.ConvertToItemSSHCertificate(certificate))
		issued.AuthorityTitle = authorityItem.Overview.Title
		return issued, nil
	}
	keyVault, err := access.findVault(ctx, change.KeyVaultID)
	if err != nil {
		return cliprotocol.SSHCertificate{}, err
	}
	keyItem, err := access.getItem(ctx, change.KeyVaultID, change.KeyItemID)
	if err != nil {
		return cliprotocol.SSHCertificate{}, err
	}
	publicKey, err := sshcert.ReadItemPublicKey(keyItem)
	if err != nil {
		return cliprotocol.SSHCertificate{}, err
	}
	request := sshcert.UserRequest{
		KeyID: sshcert.BuildKeyID(access.currentState.Email, keyItem.Overview.Title), Principals: change.Principals,
		Validity: time.Duration(change.ValiditySeconds) * time.Second, Extensions: change.Extensions, ForceCommand: change.ForceCommand, SourceAddresses: change.SourceAddresses,
	}
	certificate, err := sshcert.IssueUserCertificate(signer, policy, publicKey, request, now, nil)
	if err != nil {
		return cliprotocol.SSHCertificate{}, err
	}
	issued := app.ConvertToCommandLineSSHCertificate(app.ConvertToItemSSHCertificate(certificate))
	issued.AuthorityTitle, issued.KeyVaultID, issued.KeyVaultName, issued.KeyItemID, issued.KeyTitle = authorityItem.Overview.Title, keyVault.ID, keyVault.Name, keyItem.ID, keyItem.Overview.Title
	if apitypes.CanWriteItems(keyVault.Role) {
		changed := *keyItem
		changed.Details.Fields = slices.Clone(keyItem.Details.Fields)
		if err := sshcert.AddCertificate(&changed, certificate, now); err != nil {
			return cliprotocol.SSHCertificate{}, err
		}
		if err := access.saveItem(ctx, keyVault.ID, &changed); err != nil {
			return cliprotocol.SSHCertificate{}, err
		}
		issued.IsSaved = true
	}
	return issued, nil
}

func (access *standaloneBackend) listSSHCertificates(ctx context.Context) ([]cliprotocol.SSHCertificate, error) {
	if err := access.loadVaults(ctx); err != nil {
		return nil, err
	}
	authorityTitles := map[string]string{}
	keys := []struct {
		vaultID, vaultName string
		item               item.Item
	}{}
	for _, vault := range access.vaultsByID {
		items, err := access.listItems(ctx, vault.ID)
		if err != nil {
			return nil, err
		}
		for _, vaultItem := range items {
			if !vaultItem.IsCategory(item.CategorySSHKey) {
				continue
			}
			authorityTitles[vaultItem.Overview.Fingerprint] = vaultItem.Overview.Title
			keys = append(keys, struct {
				vaultID, vaultName string
				item               item.Item
			}{vault.ID, vault.Name, vaultItem})
		}
	}
	certificates := []cliprotocol.SSHCertificate{}
	now := time.Now()
	for index := range keys {
		key := &keys[index]
		for _, certificate := range sshcert.ListCurrentCertificates(&key.item, now) {
			converted := app.ConvertToCommandLineSSHCertificate(app.ConvertToItemSSHCertificate(certificate))
			converted.AuthorityTitle = authorityTitles[converted.AuthorityFingerprint]
			converted.KeyVaultID, converted.KeyVaultName, converted.KeyItemID, converted.KeyTitle, converted.IsSaved = key.vaultID, key.vaultName, key.item.ID, key.item.Overview.Title, true
			certificates = append(certificates, converted)
		}
	}
	slices.SortFunc(certificates, func(first, second cliprotocol.SSHCertificate) int {
		return strings.Compare(strings.ToLower(first.KeyTitle), strings.ToLower(second.KeyTitle))
	})
	return certificates, nil
}

// A service account only reads secrets; hisar refuses hisar ssh for it before it gets here.

func (*serviceAccountBackend) listSSHAuthorities(context.Context) ([]cliprotocol.SSHAuthority, error) {
	return nil, errReadOnly
}
func (*serviceAccountBackend) saveSSHAuthority(context.Context, string, string, string, string, cliprotocol.SSHAuthorityChange) (cliprotocol.SSHAuthority, error) {
	return cliprotocol.SSHAuthority{}, errReadOnly
}
func (*serviceAccountBackend) removeSSHAuthority(context.Context, string, string) error {
	return errReadOnly
}
func (*serviceAccountBackend) issueSSHCertificate(context.Context, bool, cliprotocol.SSHCertificateChange) (cliprotocol.SSHCertificate, error) {
	return cliprotocol.SSHCertificate{}, errReadOnly
}
func (*serviceAccountBackend) listSSHCertificates(context.Context) ([]cliprotocol.SSHCertificate, error) {
	return nil, errReadOnly
}
