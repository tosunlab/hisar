package apitypes

import "time"

// Service accounts (docs/docs/security/service-accounts.md): ServiceAccountTokenEnvironment names the variable hisar reads a token from.
const ServiceAccountTokenEnvironment = "HISAR_SERVICE_ACCOUNT_TOKEN"

const (
	// MinServiceAccountLifetime and MaxServiceAccountLifetime bound a service account's expiry after its creation.
	MinServiceAccountLifetime     = 24 * time.Hour
	MaxServiceAccountLifetime     = 366 * 24 * time.Hour
	DefaultServiceAccountLifetime = 90 * 24 * time.Hour
)

// ServiceAccountKeys are a service account's public keys and its creator's signature over them.
type ServiceAccountKeys struct {
	KEM              []byte `json:"kem"`
	Sign             []byte `json:"sign"`
	KEMSig           []byte `json:"kemSig"`
	CreatorSignature []byte `json:"creatorSignature"`
}

type CreateServiceAccountRequest struct {
	ID        string             `json:"id"`
	EncName   []byte             `json:"encName"`
	ExpiresAt time.Time          `json:"expiresAt"`
	Verifier  []byte             `json:"verifier"`
	EncKeyset []byte             `json:"encKeyset"`
	Keys      ServiceAccountKeys `json:"keys"`
	// RequireApproval makes every sign-in wait for the creator's approval (docs/docs/security/service-accounts.md).
	RequireApproval bool `json:"requireApproval,omitempty"`
}

// UpdateServiceAccountRequest turns approval on; false is refused, since approval cannot be turned off (docs/docs/security/service-accounts.md).
type UpdateServiceAccountRequest struct {
	RequireApproval bool `json:"requireApproval"`
}

// MaxServiceAccountContextLength bounds what a runner says about itself in a sign-in that waits for approval.
const MaxServiceAccountContextLength = 256

type ServiceAccountGrant struct {
	VaultID       string    `json:"vaultId"`
	KeyGeneration int64     `json:"keyGeneration"`
	GrantedAt     time.Time `json:"grantedAt"`
}

// ServiceAccount is what its creator sees.
type ServiceAccount struct {
	ID         string                `json:"id"`
	EncName    []byte                `json:"encName"`
	CreatedAt  time.Time             `json:"createdAt"`
	ExpiresAt  time.Time             `json:"expiresAt"`
	LastUsedAt *time.Time            `json:"lastUsedAt,omitempty"`
	Keys       ServiceAccountKeys    `json:"keys"`
	Vaults     []ServiceAccountGrant `json:"vaults"`
	// RequireApproval: every sign-in waits for the creator's approval.
	RequireApproval bool `json:"requireApproval"`
}

type GrantServiceAccountVaultRequest struct {
	WrappedKey    []byte `json:"wrappedKey"`
	KeyGeneration int64  `json:"keyGeneration"`
}

type ServiceAccountSignInRequest struct {
	ServiceAccountID string `json:"serviceAccountId"`
	AuthKey          []byte `json:"authKey"`
	// Context is what the runner says about itself, shown to the approver; ApprovalRequestID claims an approved
	// sign-in (docs/docs/security/service-accounts.md).
	Context           string `json:"context,omitempty"`
	ApprovalRequestID string `json:"approvalRequestId,omitempty"`
}

// ServiceAccountSignInResponse is a session, or (202) the approval request the sign-in waits for, with nothing else.
type ServiceAccountSignInResponse struct {
	Token             string                    `json:"token,omitempty"`
	ExpiresAt         time.Time                 `json:"expiresAt"`
	ServiceAccount    ServiceAccountCredentials `json:"serviceAccount"`
	ApprovalRequestID string                    `json:"approvalRequestId,omitempty"`
	ApprovalExpiresAt *time.Time                `json:"approvalExpiresAt,omitempty"`
}

// ServiceAccountCredentials are what a signed-in service account opens its keyset with and checks it against.
type ServiceAccountCredentials struct {
	ID        string    `json:"id"`
	EncKeyset []byte    `json:"encKeyset"`
	ExpiresAt time.Time `json:"expiresAt"`
	KEM       []byte    `json:"kem"`
	Sign      []byte    `json:"sign"`
}

// ServiceAccountVault is a vault a service account reads. GrantKeyGeneration below KeyGeneration means the vault was
// rotated after the grant, so WrappedKey no longer opens its items.
type ServiceAccountVault struct {
	ID                 string `json:"id"`
	Type               string `json:"type"`
	OrganizationID     string `json:"organizationId,omitempty"`
	EncName            []byte `json:"encName"`
	Seq                int64  `json:"seq"`
	KeyGeneration      int64  `json:"keyGeneration"`
	WrappedKey         []byte `json:"wrappedKey"`
	GrantKeyGeneration int64  `json:"grantKeyGeneration"`
}
