// Package localstate persists a device's session state and keeps the Secret Key in the OS keychain.
package localstate

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/zalando/go-keyring"

	"github.com/tryhisar/hisar/core/apitypes"
	"github.com/tryhisar/hisar/core/crypt"
)

const keyringService = "hisar"

// SecretKeyEnvironmentVariable overrides the keychain, for headless machines and scripting.
const SecretKeyEnvironmentVariable = "HISAR_SECRET_KEY"

// ErrNoSecretService means Linux has no keyring to keep the Secret Key: no Secret Service on the session D-Bus.
var ErrNoSecretService = errors.New("no keyring is running to keep the Secret Key: start GNOME Keyring or KWallet " +
	"(any Secret Service), or set " + SecretKeyEnvironmentVariable + " to your Secret Key")

// classifyKeyringError names a missing Secret Service, which go-keyring reports only as a D-Bus error.
func classifyKeyringError(err error, checkSecretService func() error) error {
	if err == nil || errors.Is(err, keyring.ErrNotFound) {
		return err
	}
	if checkSecretService() != nil {
		return fmt.Errorf("%w (%v)", ErrNoSecretService, err)
	}
	return err
}

// PushRegistration is the push relay's handle for this phone's push token, with what it was made from, so the phone asks
// the relay again only when the token or the relay changes.
type PushRegistration struct {
	RelayURL  string `json:"relayURL"`
	TokenHash string `json:"tokenHash"`
	Handle    string `json:"handle"`
	// LiveActivityTokenHash and LiveActivityHandle are the same for the iPhone's push-to-start token for approval Live
	// Activities, from the same relay.
	LiveActivityTokenHash string `json:"liveActivityTokenHash,omitempty"`
	LiveActivityHandle    string `json:"liveActivityHandle,omitempty"`
}

type State struct {
	Server              string            `json:"server"`
	Email               string            `json:"email"`
	AccountID           string            `json:"accountId"`
	Token               string            `json:"token"`
	DeviceID            string            `json:"deviceId"`
	Pins                map[string][]byte `json:"pins,omitempty"`
	Seqs                map[string]int64  `json:"seqs,omitempty"`
	RecoveryOperationID string            `json:"recoveryOperationId,omitempty"`
	// Push is this phone's registration with the push relay for the signed-in account; empty until it has one.
	Push PushRegistration `json:"push,omitzero"`
	// SigningPublicKey is the signed-in account's public signing key, kept so a locked phone can check the approval
	// previews a Mac of the account signed (approval.OpenPushPreview).
	SigningPublicKey []byte `json:"signingPublicKey,omitempty"`

	// BiometricUnlock is the account unlock key sealed with a key kept in the OS keychain.
	BiometricUnlock      []byte    `json:"biometricUnlock,omitempty"`
	LastPasswordUnlockAt time.Time `json:"lastPasswordUnlockAt,omitzero"`
	// SecurityKeys are the FIDO2 security keys that unlock this device (crypt.SecurityKeyUnlock); never sent or synced.
	SecurityKeys []SecurityKey `json:"securityKeys,omitempty"`

	PairedBrowsers []PairedBrowser `json:"pairedBrowsers,omitempty"`
	// IsExactHostMatch limits browser autofill to the item's exact host instead of its registrable domain.
	IsExactHostMatch bool `json:"exactHostMatch,omitempty"`
	// AgentVaultIDs lists the vaults coding agents may see through hisar mcp; every other vault is invisible to them.
	AgentVaultIDs []string `json:"agentVaults,omitempty"`
	// SealedAgentGrants are what recognized coding agent harnesses may do without asking, in any of their sessions,
	// sealed with the account's key (crypt.SealAgentGrants): another program of the user can write this file, but not a
	// grant Hisar opens. Signing out ends them with the account.
	SealedAgentGrants []byte `json:"sealedAgentGrants,omitempty"`

	// Settings are this device's preferences; Reset keeps them. Embedded, so state.json keeps its flat keys.
	Settings

	path string
}

// Settings are device preferences of the apps that outlive signing out.
type Settings struct {
	// IsAutomaticUpdateCheckDisabled turns off the desktop app's automatic update check.
	IsAutomaticUpdateCheckDisabled bool `json:"automaticUpdateCheckDisabled,omitempty"`
	// IsCommandLineIntegrationDisabled turns off the desktop app's CLI socket.
	IsCommandLineIntegrationDisabled bool `json:"commandLineIntegrationDisabled,omitempty"`
	// IsCompactSSHApproval shows SSH approvals as a card at the top right.
	IsCompactSSHApproval bool `json:"compactSSHApproval,omitempty"`
	// AutoLockSeconds is the chosen auto-lock delay (0: the default).
	AutoLockSeconds int `json:"autoLockSeconds,omitempty"`
	// IsAlwaysAgentAccessWhileLockedEnabled keeps only Always-granted values in memory when the app locks.
	IsAlwaysAgentAccessWhileLockedEnabled bool `json:"alwaysAgentAccessWhileLocked,omitempty"`
	// IsPhoneApprovalDisabled stops sending approval dialogs to the account's phones.
	IsPhoneApprovalDisabled bool `json:"phoneApprovalDisabled,omitempty"`
	// IsLiveActivityDisabled stops an iPhone from showing waiting approvals as Live Activities on its Lock Screen.
	IsLiveActivityDisabled bool `json:"liveActivityDisabled,omitempty"`
	// SigningRememberSeconds is how long an approved commit signature may be remembered (0: always ask).
	SigningRememberSeconds int `json:"signingRememberSeconds,omitempty"`
	// SSHRememberSeconds is how long a remembered SSH approval lasts (0: the default, 1 hour; -1: until Hisar locks).
	SSHRememberSeconds int `json:"sshRememberSeconds,omitempty"`
	// ApprovalMethod is what confirms the approval dialogs on the desktop: empty for Touch ID or the fingerprint where
	// ready and otherwise the dialog as before, "security-key" or "either" (docs/docs/security/accounts.md#approving-with-a-security-key).
	ApprovalMethod string `json:"approvalMethod,omitempty"`
	// IsOpenAtLoginConfigured records that the desktop app registered its login item once.
	IsOpenAtLoginConfigured bool `json:"openAtLoginConfigured,omitempty"`
	// IsOpenAtLoginDisabled is set when the user turned "Open Hisar at login" off.
	IsOpenAtLoginDisabled bool `json:"openAtLoginDisabled,omitempty"`
	// Appearance ("system", "light", "dark") and Color ("neutral", "blue", "purple", "green") are this device's theme;
	// empty means the defaults.
	Appearance string `json:"appearance,omitempty"`
	Color      string `json:"color,omitempty"`
	// DisabledPushKinds are the push notification kinds the user turned off on this phone; the others are on.
	DisabledPushKinds []string `json:"disabledPushKinds,omitempty"`
	// IsWebsiteIconsDisabled stops this device from fetching website icons for logins.
	IsWebsiteIconsDisabled bool `json:"websiteIconsDisabled,omitempty"`
	// LastServer is the server this device last signed in to; signing out keeps it, so the sign-in form opens on it
	// rather than the default server. No email or other account data is kept.
	LastServer string `json:"lastServer,omitempty"`
	// AgentHosts are the apps a coding agent harness ran in. The desktop app answers their callers without a terminal
	// and without a harness one connection at a time, and never as launchers.
	AgentHosts []AgentHost `json:"agentHosts,omitempty"`
	// IsAgentSignInEnabled lets coding agents ask Hisar for Mac or Linux to sign in to websites in their browser windows.
	IsAgentSignInEnabled bool `json:"agentSignIn,omitempty"`
	// IsBreachCheckEnabled lets Password health send the first five characters of each password's SHA-1 hash to
	// haveibeenpwned.com to find breached passwords; off by default.
	IsBreachCheckEnabled bool `json:"breachCheck,omitempty"`
}

// AgentHost is an app as the desktop app verified its code signature: bundle path and Team ID.
type AgentHost struct {
	Path   string `json:"path"`
	TeamID string `json:"teamId"`
}

// SecurityKey is one security key enrolled to unlock this device: a credential on the key, the PRF input it is asked
// for, and the account unlock key sealed so that only that PRF output opens it.
type SecurityKey struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	RelyingPartyID string `json:"rpId"`
	CredentialID   []byte `json:"credentialId"`
	PRFSalt        []byte `json:"prfSalt"`
	// IsUserVerified: the key checked its PIN (or the user's fingerprint) when it was added, so every unlock must too.
	IsUserVerified  bool   `json:"userVerified,omitempty"`
	SealedSeed      []byte `json:"sealedSeed"`
	SealedPublicKey []byte `json:"sealedPublicKey"`
	SealedUnlockKey []byte `json:"sealedUnlockKey"`
	// SealedCredentialPublicKey is the credential's ES256 public key, sealed with K_user, that approvals verify the key's
	// signature with; keys added before approvals have none and only unlock.
	SealedCredentialPublicKey []byte    `json:"sealedCredentialPublicKey,omitempty"`
	AddedAt                   time.Time `json:"addedAt"`
	LastUsedAt                time.Time `json:"lastUsedAt,omitzero"`
}

type PairedBrowser struct {
	InstanceID string    `json:"instanceId"`
	Browser    string    `json:"browser"`
	TokenHash  []byte    `json:"tokenHash"`
	PairedAt   time.Time `json:"pairedAt"`
	LastUsedAt time.Time `json:"lastUsedAt"`
}

func (s *State) GetSeq(vaultID string) int64      { return s.Seqs[vaultID] }
func (s *State) SetSeq(vaultID string, seq int64) { s.Seqs[vaultID] = seq }

// GetPath returns the value of environmentVariable if set, otherwise <user config dir>/hisar/<fileName>.
func GetPath(environmentVariable, fileName string) (string, error) {
	if path := os.Getenv(environmentVariable); path != "" {
		return path, nil
	}
	configDir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(configDir, "hisar", fileName), nil
}

func Load(path string) (*State, error) {
	state := &State{path: path}
	encodedState, err := readPrivateFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	if len(encodedState) > 0 {
		if err := json.Unmarshal(encodedState, state); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
	}
	if state.Pins == nil {
		state.Pins = map[string][]byte{}
	}
	if state.Seqs == nil {
		state.Seqs = map[string]int64{}
	}
	return state, nil
}

// readPrivateFile reads the state and first makes a file others can read readable only by the user, since it holds the
// bearer token; Save would only replace it at the next change.
func readPrivateFile(path string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if info.Mode().Perm()&0o077 != 0 {
		if err := file.Chmod(0o600); err != nil {
			return nil, fmt.Errorf("%s: make it readable only by you: %w", path, err)
		}
	}
	return io.ReadAll(file)
}

// Save writes a new file readable only by the user and renames it over the state, so it never writes through a file
// another process put in the directory.
func (s *State) Save() error {
	directory := filepath.Dir(s.path)
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return err
	}
	encodedState, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	temporaryFile, err := os.CreateTemp(directory, filepath.Base(s.path)+".*.tmp")
	if err != nil {
		return err
	}
	_, err = temporaryFile.Write(encodedState)
	if err == nil {
		err = temporaryFile.Sync()
	}
	if closeErr := temporaryFile.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(temporaryFile.Name(), s.path)
	}
	if err != nil {
		os.Remove(temporaryFile.Name())
	}
	return err
}

// Reset forgets the account, session, pins and seqs but keeps the file location and the device preferences.
// Reset forgets the account and keeps the device settings, remembering the server the account was on as LastServer
// (a state already signed out keeps the one it has).
func (s *State) Reset() {
	settings := s.Settings
	if s.Server != "" {
		settings.LastServer = s.Server
	}
	*s = State{path: s.path, Pins: map[string][]byte{}, Seqs: map[string]int64{}, Settings: settings}
}

// IsMemberKeyChanged reports whether a signing key differs from the one pinned for the account.
func (s *State) IsMemberKeyChanged(accountID string, signingPublicKey []byte) bool {
	pinned, found := s.Pins[accountID]
	return found && !bytes.Equal(pinned, signingPublicKey)
}

// CheckMemberPin trusts a member's signing key on first use and refuses it if it changes later.
// The caller saves the state.
func (s *State) CheckMemberPin(member *apitypes.Member) error {
	if s.IsMemberKeyChanged(member.AccountID, member.PublicKeys.Sign) {
		return fmt.Errorf("the signing key of %s changed since you last shared with them; stopping", member.Email)
	}
	s.Pins[member.AccountID] = append([]byte(nil), member.PublicKeys.Sign...)
	return nil
}

func (s *State) IsLoggedIn() bool {
	return s.Token != "" && s.AccountID != ""
}

// LoadSecretKey reads the Secret Key from SecretKeyEnvironmentVariable, or else the keychain.
func LoadSecretKey(accountID string) (crypt.SecretKey, error) {
	encodedSecretKey := os.Getenv(SecretKeyEnvironmentVariable)
	if encodedSecretKey == "" {
		var err error
		if encodedSecretKey, err = keyring.Get(keyringService, accountID); err != nil {
			if err := classifyKeyringError(err, checkSecretService); errors.Is(err, ErrNoSecretService) {
				return crypt.SecretKey{}, err
			}
			return crypt.SecretKey{}, fmt.Errorf("Secret Key not found in keychain: %w", err)
		}
	}
	secretKey, err := crypt.ParseSecretKey(encodedSecretKey)
	if err != nil {
		return secretKey, err
	}
	if secretKey.AccountID != accountID {
		return secretKey, errors.New("Secret Key belongs to a different account")
	}
	return secretKey, nil
}

func StoreSecretKey(secretKey crypt.SecretKey) error {
	if os.Getenv(SecretKeyEnvironmentVariable) != "" {
		return nil
	}
	return classifyKeyringError(keyring.Set(keyringService, secretKey.AccountID, secretKey.Encode()), checkSecretService)
}

func DeleteSecretKey(accountID string) error {
	if os.Getenv(SecretKeyEnvironmentVariable) != "" {
		return nil
	}
	err := keyring.Delete(keyringService, accountID)
	if errors.Is(err, keyring.ErrNotFound) {
		return nil
	}
	return classifyKeyringError(err, checkSecretService)
}
