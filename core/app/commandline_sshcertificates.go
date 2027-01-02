package app

import (
	"github.com/tryhisar/hisar/core/cliprotocol"
	"github.com/tryhisar/hisar/core/clisocket"
)

// answerSSHCertificateRequest answers the requests of FeatureSSHCertificates (docs/docs/security/ssh-agent.md#ssh-certificates); isHandled is false for every other
// type. The clisocket server has already pinned an issue request to what the user approved (DescribeSSHCertificate).
func (bridge *CommandLineBridge) answerSSHCertificateRequest(request *cliprotocol.Request) (result any, isHandled bool, err error) {
	s := bridge.service
	switch request.Type {
	case cliprotocol.TypeListSSHAuthority:
		authorities, err := s.ListSSHCertificateAuthority()
		listed := cliprotocol.SSHAuthorityListResult{Authorities: []cliprotocol.SSHAuthority{}}
		for _, authority := range authorities {
			listed.Authorities = append(listed.Authorities, ConvertToCommandLineSSHAuthority(authority))
		}
		return listed, true, err
	case cliprotocol.TypeCreateSSHAuthority, cliprotocol.TypeSetSSHAuthority:
		if request.SSHAuthority == nil {
			return nil, true, cliprotocol.NewError(cliprotocol.ErrorInvalidRequest, "the certificate authority's policy is missing")
		}
		vaultID, itemID := request.VaultID, request.ItemID
		if request.Type == cliprotocol.TypeCreateSSHAuthority {
			// The policy is checked before a key is generated, so a bad policy leaves no stray key behind.
			if _, err := ConvertFromSSHCertificatePolicy(ConvertFromCommandLineSSHPolicy(request.SSHAuthority.Policy)).Normalize(); err != nil {
				return nil, true, cliprotocol.NewError(cliprotocol.ErrorInvalidRequest, err.Error())
			}
			key, err := s.GenerateSSHKey(vaultID, request.Name, request.SSHAuthority.KeyType)
			if err != nil {
				return nil, true, err
			}
			itemID = key.ID
		}
		if _, err := s.SetSSHCertificateAuthority(vaultID, itemID, ConvertFromCommandLineSSHPolicy(request.SSHAuthority.Policy)); err != nil {
			return nil, true, err
		}
		return bridge.findCommandLineSSHAuthority(vaultID, itemID)
	case cliprotocol.TypeRemoveSSHAuthority:
		_, err := s.RemoveSSHCertificateAuthority(request.VaultID, request.ItemID)
		return nil, true, err
	case cliprotocol.TypeIssueSSHCertificate:
		change := request.SSHCertificate
		if change == nil {
			return nil, true, cliprotocol.NewError(cliprotocol.ErrorInvalidRequest, "the certificate is missing")
		}
		issued, err := s.IssueSSHCertificate(convertFromCommandLineIssue(change))
		if err != nil {
			return nil, true, err
		}
		certificate := ConvertToCommandLineSSHCertificate(issued.Certificate)
		certificate.KeyVaultID, certificate.KeyItemID, certificate.KeyTitle, certificate.IsSaved = change.KeyVaultID, change.KeyItemID, issued.Key.Title, issued.IsSaved
		return certificate, true, nil
	case cliprotocol.TypeIssueSSHHostCertificate:
		change := request.SSHCertificate
		if change == nil {
			return nil, true, cliprotocol.NewError(cliprotocol.ErrorInvalidRequest, "the certificate is missing")
		}
		issued, err := IssueHostCertificate(s, convertFromCommandLineHostIssue(change))
		return ConvertToCommandLineSSHCertificate(issued), true, err
	case cliprotocol.TypeListSSHCertificate:
		keys, err := ListSSHKeyCertificates(s)
		listed := cliprotocol.SSHCertificateListResult{Certificates: []cliprotocol.SSHCertificate{}}
		for _, key := range keys {
			for _, certificate := range key.Certificates {
				converted := ConvertToCommandLineSSHCertificate(certificate)
				converted.KeyVaultID, converted.KeyVaultName, converted.KeyItemID, converted.KeyTitle, converted.IsSaved = key.VaultID, key.VaultName, key.ItemID, key.Title, true
				listed.Certificates = append(listed.Certificates, converted)
			}
		}
		return listed, true, err
	}
	return nil, false, nil
}

func (bridge *CommandLineBridge) findCommandLineSSHAuthority(vaultID, itemID string) (any, bool, error) {
	authorities, err := bridge.service.ListSSHCertificateAuthority()
	if err != nil {
		return nil, true, err
	}
	for _, authority := range authorities {
		if authority.VaultID == vaultID && authority.ItemID == itemID {
			return ConvertToCommandLineSSHAuthority(authority), true, nil
		}
	}
	return nil, true, cliprotocol.NewError(cliprotocol.ErrorNotFound, "the certificate authority was not found after saving it")
}

// DescribeSSHCertificate resolves an issue request with its authority's policy for the approval window
// (clisocket.SSHCertificateDescriber), and returns the change with the resolved values, which the handler then signs.
func (bridge *CommandLineBridge) DescribeSSHCertificate(request *cliprotocol.Request) (clisocket.SSHCertificateDescription, *cliprotocol.SSHCertificateChange, error) {
	s := bridge.service
	change := *request.SSHCertificate
	if request.Type == cliprotocol.TypeIssueSSHHostCertificate {
		resolved, err := ResolveHostCertificateIssue(s, convertFromCommandLineHostIssue(&change))
		if err != nil {
			return clisocket.SSHCertificateDescription{}, nil, convertDescribeError(err)
		}
		change.HostNames, change.ValiditySeconds = resolved.Issue.HostNames, resolved.Issue.ValiditySeconds
		change.KeyVaultID, change.KeyItemID, change.Principals, change.Extensions, change.ForceCommand, change.SourceAddresses = "", "", nil, nil, "", nil
		return clisocket.SSHCertificateDescription{
			IsHost: true, AuthorityTitle: resolved.AuthorityTitle, HostFingerprint: resolved.HostFingerprint, Principals: resolved.Request.HostNames, Validity: resolved.Request.Validity,
		}, &change, nil
	}
	resolved, err := ResolveSSHCertificateIssue(s, convertFromCommandLineIssue(&change))
	if err != nil {
		return clisocket.SSHCertificateDescription{}, nil, convertDescribeError(err)
	}
	change.Principals, change.ValiditySeconds, change.Extensions = resolved.Issue.Principals, resolved.Issue.ValiditySeconds, resolved.Issue.Extensions
	change.ForceCommand, change.SourceAddresses, change.HostPublicKey, change.HostNames = resolved.Issue.ForceCommand, resolved.Issue.SourceAddresses, "", nil
	userRequest := resolved.Request
	return clisocket.SSHCertificateDescription{
		AuthorityTitle: resolved.AuthorityTitle, KeyTitle: resolved.KeyTitle, Principals: userRequest.Principals, Validity: userRequest.Validity,
		Extensions: userRequest.Extensions, ForceCommand: userRequest.ForceCommand, SourceAddresses: userRequest.SourceAddresses,
	}, &change, nil
}

// convertDescribeError keeps a locked, signed-out or missing answer as it is, and makes a policy's refusal an invalid
// request, whose sentence hisar prints.
func convertDescribeError(err error) error {
	converted := convertCommandLineError(err)
	if responseError, isResponse := converted.(*cliprotocol.ResponseError); isResponse && responseError.Code == cliprotocol.ErrorInternal {
		return cliprotocol.NewError(cliprotocol.ErrorInvalidRequest, err.Error())
	}
	return converted
}

func convertFromCommandLineIssue(change *cliprotocol.SSHCertificateChange) SSHCertificateIssue {
	return SSHCertificateIssue{
		AuthorityVaultID: change.AuthorityVaultID, AuthorityItemID: change.AuthorityItemID, KeyVaultID: change.KeyVaultID, KeyItemID: change.KeyItemID,
		Principals: change.Principals, ValiditySeconds: change.ValiditySeconds, Extensions: change.Extensions, ForceCommand: change.ForceCommand,
		SourceAddresses: change.SourceAddresses,
	}
}

func convertFromCommandLineHostIssue(change *cliprotocol.SSHCertificateChange) HostCertificateIssue {
	return HostCertificateIssue{
		AuthorityVaultID: change.AuthorityVaultID, AuthorityItemID: change.AuthorityItemID, HostPublicKey: change.HostPublicKey,
		HostNames: change.HostNames, ValiditySeconds: change.ValiditySeconds,
	}
}

// ConvertFromCommandLineSSHPolicy is shared with hisar's standalone backend.
func ConvertFromCommandLineSSHPolicy(policy cliprotocol.SSHAuthorityPolicy) SSHCertificatePolicy {
	return SSHCertificatePolicy{
		DefaultPrincipals: policy.DefaultPrincipals, AllowedPrincipals: policy.AllowedPrincipals, DefaultValiditySeconds: policy.DefaultValiditySeconds,
		MaximumValiditySeconds: policy.MaximumValiditySeconds, Extensions: policy.Extensions, ForceCommand: policy.ForceCommand, SourceAddresses: policy.SourceAddresses,
	}
}

func convertToCommandLineSSHPolicy(policy SSHCertificatePolicy) cliprotocol.SSHAuthorityPolicy {
	return cliprotocol.SSHAuthorityPolicy{
		DefaultPrincipals: policy.DefaultPrincipals, AllowedPrincipals: policy.AllowedPrincipals, DefaultValiditySeconds: policy.DefaultValiditySeconds,
		MaximumValiditySeconds: policy.MaximumValiditySeconds, Extensions: policy.Extensions, ForceCommand: policy.ForceCommand, SourceAddresses: policy.SourceAddresses,
	}
}

// ConvertToCommandLineSSHAuthority is shared with hisar's standalone backend.
func ConvertToCommandLineSSHAuthority(authority SSHCertificateAuthoritySummary) cliprotocol.SSHAuthority {
	return cliprotocol.SSHAuthority{
		VaultID: authority.VaultID, VaultName: authority.VaultName, ItemID: authority.ItemID, Title: authority.Title, Fingerprint: authority.Fingerprint,
		KeyType: authority.KeyType, Policy: convertToCommandLineSSHPolicy(authority.Policy), PolicyError: authority.PolicyError, CanIssue: authority.CanIssue,
		TrustedUserCAKeysLine: authority.TrustedUserCAKeysLine, KnownHostsLine: authority.KnownHostsLine,
	}
}

// ConvertToCommandLineSSHCertificate is shared with hisar's standalone backend.
func ConvertToCommandLineSSHCertificate(certificate ItemSSHCertificate) cliprotocol.SSHCertificate {
	return cliprotocol.SSHCertificate{
		Text: certificate.Text, Type: certificate.Type, KeyID: certificate.KeyID, Serial: certificate.Serial, Principals: certificate.Principals,
		ValidAfter: certificate.ValidAfter, ValidBefore: certificate.ValidBefore, Extensions: certificate.Extensions, ForceCommand: certificate.ForceCommand,
		SourceAddresses: certificate.SourceAddresses, KeyFingerprint: certificate.KeyFingerprint, AuthorityFingerprint: certificate.AuthorityFingerprint,
		AuthorityTitle: certificate.AuthorityTitle,
	}
}
