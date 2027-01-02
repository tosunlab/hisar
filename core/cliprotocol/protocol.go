package cliprotocol

import (
	"strings"

	"github.com/tryhisar/hisar/core/item"
)

const (
	ProtocolVersion = 1
	MaxMessageSize  = 16 << 20
	// MaxAttachmentAddSize is the largest file attachments.add carries, base64-encoded within MaxMessageSize.
	MaxAttachmentAddSize = 8 << 20
	MaxImportBatch       = 10
	MaxReferenceCount    = 500
	// MaxAgentReferenceCount limits run_with_secrets, whose approval dialog lists every secret.
	MaxAgentReferenceCount = 100
	SocketEnvironment      = "HISAR_CLI_SOCKET"
)

// Features name what an app understands beyond ProtocolVersion, so a newer hisar can tell an older app apart without
// a version bump, which would turn off app mode for every command.
const (
	// FeatureSecureNotes: items.save creates the category ItemChange.Category names.
	FeatureSecureNotes = "secure-notes"
	// FeatureCreditCards: items.save creates credit-card items from their named fields.
	FeatureCreditCards = "credit-cards"
	// FeatureIdentities: items.save creates identity items from their named fields.
	FeatureIdentities = "identities"
	// FeatureAPICredentials: items.save creates api-credential items from their named fields.
	FeatureAPICredentials = "api-credentials"
	// FeatureAddresses: items.save creates address items from their named fields.
	FeatureAddresses = "addresses"
	// FeatureSoftwareLicenses: items.save creates software license items from their named fields.
	FeatureSoftwareLicenses = "software-licenses"
	// FeatureServers: items.save creates server items from their named fields and login data.
	FeatureServers = "servers"
	// FeatureDatabases: items.save creates database items from their named fields and login data.
	FeatureDatabases = "databases"
	// FeatureFavorites: favorites.list, favorites.add and favorites.remove; items.import stars Item.IsFavorite items.
	FeatureFavorites = "favorites"
	// FeatureTags: items.list and items.get return each item's tags, and items.save takes ItemChange.Tags.
	FeatureTags          = "tags"
	FeatureSignedSharing = "signed-sharing"
	// FeatureOrganizations: the organizations.*, teams.* requests, vaults.give-to-team, vaults.take-from-team and
	// vaults.create-organization-vault, and Vault.OrganizationID.
	FeatureOrganizations = "organizations"
	// FeatureAgentRunInputs: agent.secrets.resolve takes Request.Stdin and Request.Environment and shows them in the
	// approval; hisar mcp refuses a command with literal stdin or env-file values on an app without it.
	FeatureAgentRunInputs   = "agent-run-inputs"
	FeatureExportProvenance = "export-provenance"
	FeatureReadIssues       = "read-issues"
	FeatureImportScope      = "import-scope"
	// FeatureAgentSignIn: agent.signin signs the agent in to the website in Request.Window, with the login Request.ItemID
	// names or the one saved for the page; hisar mcp refuses sign_in on an app without it.
	FeatureAgentSignIn = "agent-sign-in"
	// FeatureServiceAccounts: the service-accounts.* requests (docs/docs/security/service-accounts.md).
	FeatureServiceAccounts = "service-accounts"
	// FeatureItemHistory: items.history lists an item's versions, items.history.get returns one by Request.Revision and
	// items.history.restore saves it as the current version.
	FeatureItemHistory = "item-history"
	// FeatureTrash: items.trash lists a vault's recently deleted items and items.restore brings one back.
	FeatureTrash = "trash"
	// FeatureAttachments: items.get returns Item.Attachments, and attachments.read, attachments.add and
	// attachments.remove read, add and remove an item's files.
	FeatureAttachments = "attachments"
	// FeatureAudit: items.audit returns the password health report (AuditResult).
	FeatureAudit = "audit"
)

// ListFeatures returns the features this build of the app announces in hello, then every launcher request type, so a
// launcher checks the exact request it is about to send.
func ListFeatures() []string {
	features := []string{FeatureSecureNotes, FeatureCreditCards, FeatureIdentities, FeatureFavorites, FeatureAPICredentials, FeatureTags, FeatureAddresses, FeatureSoftwareLicenses, FeatureServers, FeatureDatabases, FeatureOrganizations, FeatureAgentRunInputs, FeatureSignedSharing, FeatureImportScope, FeatureAgentSignIn, FeatureTrash, FeatureServiceAccounts}
	features = append(features, FeatureExportProvenance)
	features = append(features, FeatureReadIssues)
	features = append(features, FeatureAttachments)
	features = append(features, FeatureAudit)
	features = append(features, FeatureItemHistory)
	features = append(features, FeatureSSHCertificates)
	return append(features, ListLauncherRequestTypes()...)
}

// GetCategoryFeature returns the feature an app must announce before items.save may create an item of category, or ""
// when every app can (logins).
func GetCategoryFeature(category string) string {
	return map[string]string{
		item.CategorySecureNote: FeatureSecureNotes, item.CategoryCreditCard: FeatureCreditCards, item.CategoryIdentity: FeatureIdentities,
		item.CategoryAPICredential:   FeatureAPICredentials,
		item.CategoryAddress:         FeatureAddresses,
		item.CategorySoftwareLicense: FeatureSoftwareLicenses,
		item.CategoryServer:          FeatureServers,
		item.CategoryDatabase:        FeatureDatabases,
	}[category]
}

const (
	StateSignedOut = "signed-out"
	StateLocked    = "locked"
	StateUnlocked  = "unlocked"
)

const (
	TypeHello       = "hello"
	TypeAccount     = "account"
	TypeListVault   = "vaults.list"
	TypeCreateVault = "vaults.create"
	TypeReadVault   = "vaults.read"
	TypeReadItem    = "items.read"
	TypeListItem    = "items.list"
	TypeGetItem     = "items.get"
	TypeGetCode     = "items.code"
	TypeSaveItem    = "items.save"
	TypeDeleteItem  = "items.delete"
	TypeImportItem  = "items.import"
	// TypeListTrash and TypeRestoreItem need FeatureTrash.
	TypeListTrash     = "items.trash"
	TypeRestoreItem   = "items.restore"
	TypeListPeople    = "people.list"
	TypeShareVault    = "vaults.share"
	TypeUnshareVault  = "vaults.unshare"
	TypeInvite        = "invite"
	TypeListDevice    = "devices.list"
	TypeRevokeDevice  = "devices.revoke"
	TypeResolveSecret = "secrets.resolve"
	// TypeAudit is hisar audit: the password health of every vault, computed by the app; it never carries a password.
	TypeAudit = "items.audit"

	// The attachment requests need FeatureAttachments.
	TypeReadAttachment   = "attachments.read"
	TypeAddAttachment    = "attachments.add"
	TypeRemoveAttachment = "attachments.remove"

	// The item history requests need FeatureItemHistory.
	TypeListItemVersion    = "items.history"
	TypeGetItemVersion     = "items.history.get"
	TypeRestoreItemVersion = "items.history.restore"

	TypeCreateShareLink = "shareLinks.create"
	TypeListShareLink   = "shareLinks.list"
	TypeRevokeShareLink = "shareLinks.revoke"

	TypeAgentHello         = "agent.hello"
	TypeAgentListVault     = "agent.vaults.list"
	TypeAgentSearchItem    = "agent.items.search"
	TypeAgentResolveSecret = "agent.secrets.resolve"
	TypeAgentGetCode       = "agent.items.code"
	TypeAgentRevealSecret  = "agent.secrets.reveal"
	TypeAgentSignIn        = "agent.signin"

	TypeGetVaultActions = "vaults.actions"
	TypeRenameVault     = "vaults.rename"
	TypeDeleteVault     = "vaults.delete"
	TypeLeaveVault      = "vaults.leave"
	TypeExport          = "export"

	TypeListInvitation        = "invitations.list"
	TypeAcceptInvitation      = "invitations.accept"
	TypeDeclineInvitation     = "invitations.decline"
	TypeCancelInvitation      = "invitations.cancel"
	TypeConfirmShareRecipient = "invitations.confirm-recipient"

	TypeListFavorite   = "favorites.list"
	TypeAddFavorite    = "favorites.add"
	TypeRemoveFavorite = "favorites.remove"

	// The organization requests need FeatureOrganizations.
	TypeListOrganization              = "organizations.list"
	TypeGetOrganization               = "organizations.get"
	TypeCreateOrganization            = "organizations.create"
	TypeRenameOrganization            = "organizations.rename"
	TypeDeleteOrganization            = "organizations.delete"
	TypeInviteToOrganization          = "organizations.invite"
	TypeCancelOrganizationInvitation  = "organizations.cancel-invitation"
	TypeAcceptOrganizationInvitation  = "organizations.accept"
	TypeDeclineOrganizationInvitation = "organizations.decline"
	TypeSetOrganizationRole           = "organizations.set-role"
	TypeRemoveOrganizationMember      = "organizations.remove-member"
	TypeLeaveOrganization             = "organizations.leave"
	TypeCompleteOrganizationKeys      = "organizations.complete-keys"
	TypeCreateTeam                    = "teams.create"
	TypeRenameTeam                    = "teams.rename"
	TypeDeleteTeam                    = "teams.delete"
	TypeAddTeamMember                 = "teams.add-member"
	TypeRemoveTeamMember              = "teams.remove-member"
	TypeGiveVaultToTeam               = "vaults.give-to-team"
	TypeTakeVaultFromTeam             = "vaults.take-from-team"
	TypeCreateOrganizationVault       = "vaults.create-organization-vault"

	// The service account requests need FeatureServiceAccounts.
	TypeListServiceAccount            = "service-accounts.list"
	TypeCreateServiceAccount          = "service-accounts.create"
	TypeGrantServiceAccountVault      = "service-accounts.grant"
	TypeRevokeServiceAccountVault     = "service-accounts.revoke"
	TypeDeleteServiceAccount          = "service-accounts.delete"
	TypeRequireServiceAccountApproval = "service-accounts.require-approval"
)

const (
	ErrorInvalidRequest      = "invalid-request"
	ErrorIntegrationDisabled = "integration-disabled"
	ErrorSignedOut           = "signed-out"
	ErrorLocked              = "locked"
	ErrorDenied              = "denied"
	ErrorOffline             = "offline"
	ErrorNotFound            = "not-found"
	ErrorInternal            = "internal"
	ErrorUpdateRequired      = "update-required"
	// ErrorSignInRefused: Hisar would not sign in there, or stopped before it finished; Message is a sentence the agent
	// can act on.
	ErrorSignInRefused = "sign-in-refused"
)

// IsAgentRequest tells the requests of hisar mcp apart; agent.hello starts an agent connection.
func IsAgentRequest(requestType string) bool {
	return strings.HasPrefix(requestType, "agent.")
}
