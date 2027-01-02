package cliprotocol

import (
	"encoding/json"

	"github.com/tryhisar/hisar/core/item"
)

type Request struct {
	ID           string `json:"id"`
	Type         string `json:"type"`
	VaultID      string `json:"vaultID,omitempty"`
	ItemID       string `json:"itemID,omitempty"`
	Name         string `json:"name,omitempty"`
	Email        string `json:"email,omitempty"`
	Role         string `json:"role,omitempty"`
	AccountID    string `json:"accountID,omitempty"`
	DeviceID     string `json:"deviceID,omitempty"`
	InvitationID string `json:"invitationID,omitempty"`
	ReviewToken  string `json:"reviewToken,omitempty"`
	// Revision names a version in the item's history (items.history.get, items.history.restore).
	Revision string `json:"revision,omitempty"`
	// OrganizationID and TeamID name an organization and one of its teams by ID; hisar resolves names first.
	OrganizationID string           `json:"organizationID,omitempty"`
	TeamID         string           `json:"teamID,omitempty"`
	Item           *ItemChange      `json:"item,omitempty"`
	ImportedItems  []item.Item      `json:"importedItems,omitempty"`
	ImportScope    string           `json:"importScope,omitempty"`
	References     []string         `json:"references,omitempty"`
	CommandLine    []string         `json:"commandLine,omitempty"`
	ShareLink      *ShareLinkChange `json:"shareLink,omitempty"`
	ShareLinkID    string           `json:"shareLinkID,omitempty"`
	VaultDeletion  *VaultDeletion   `json:"vaultDeletion,omitempty"`
	Export         *ExportChange    `json:"export,omitempty"`
	// AttachmentID, Offset and Data are for the attachment requests: attachments.read reads from Offset, a multiple of
	// 64 KiB; attachments.add attaches Data, named Name.
	AttachmentID string `json:"attachmentID,omitempty"`
	Offset       int64  `json:"offset,omitempty"`
	Data         []byte `json:"data,omitempty"`

	AgentName        string `json:"agentName,omitempty"`
	AgentTitle       string `json:"agentTitle,omitempty"`
	AgentVersion     string `json:"agentVersion,omitempty"`
	Query            string `json:"query,omitempty"`
	Vault            string `json:"vault,omitempty"`
	WorkingDirectory string `json:"workingDirectory,omitempty"`
	// Stdin is what agent.secrets.resolve's command reads: literal text or one hisar:// reference.
	Stdin string `json:"stdin,omitempty"`
	// Environment is each NAME=value an env file sets for agent.secrets.resolve's command whose value is not a reference,
	// in the command's environment order.
	Environment []string `json:"environment,omitempty"`
	Window      *Window  `json:"window,omitempty"`

	ClientPlatform string `json:"clientPlatform,omitempty"`
	ClientVersion  string `json:"clientVersion,omitempty"`

	// Field is the field launcher.items.copy copies (IsLauncherField).
	Field string `json:"field,omitempty"`
	// Generator shapes launcher.passwords.generate; nil uses the app's defaults (24 characters, digits and symbols).
	Generator *GeneratorChange `json:"generator,omitempty"`
	// IsEditing makes launcher.items.open show the item's editor instead of its details.
	IsEditing bool `json:"isEditing,omitempty"`

	// ServiceAccountID names a service account by ID; LifetimeDays is how long service-accounts.create's lasts.
	ServiceAccountID string `json:"serviceAccountID,omitempty"`
	LifetimeDays     int    `json:"lifetimeDays,omitempty"`
	// IsApprovalRequired makes service-accounts.create create a service account whose sign-ins wait for approval.
	IsApprovalRequired bool `json:"isApprovalRequired,omitempty"`

	// SSHAuthority is the policy of ssh.authorities.create and .set; SSHCertificate is what ssh.certificates.issue and
	// ssh.host-certificates.issue ask for (FeatureSSHCertificates).
	SSHAuthority   *SSHAuthorityChange   `json:"sshAuthority,omitempty"`
	SSHCertificate *SSHCertificateChange `json:"sshCertificate,omitempty"`
}

type Response struct {
	ID     string          `json:"id"`
	OK     bool            `json:"ok"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  *ResponseError  `json:"error,omitempty"`
}

type ResponseError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *ResponseError) Error() string { return e.Message }

func NewError(code, message string) *ResponseError {
	return &ResponseError{Code: code, Message: message}
}
