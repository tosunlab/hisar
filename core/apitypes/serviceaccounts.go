package apitypes

import "time"

// Service accounts (§5.12): ServiceAccountTokenEnvironment names the variable hisar reads a token from.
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
}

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
}

type GrantServiceAccountVaultRequest struct {
	WrappedKey    []byte `json:"wrappedKey"`
	KeyGeneration int64  `json:"keyGeneration"`
}

type ServiceAccountSignInRequest struct {
	ServiceAccountID string `json:"serviceAccountId"`
	AuthKey          []byte `json:"authKey"`
}

type ServiceAccountSignInResponse struct {
	Token          string                    `json:"token"`
	ExpiresAt      time.Time                 `json:"expiresAt"`
	ServiceAccount ServiceAccountCredentials `json:"serviceAccount"`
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
