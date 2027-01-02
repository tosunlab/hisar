package app

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/tryhisar/hisar/core/item"
	"github.com/tryhisar/hisar/core/sshkey"
	"golang.org/x/crypto/ssh"
)

// Security key SSH keys (docs/docs/security/ssh-agent.md#security-key-ssh-keys): an ssh-key item whose private key is an OpenSSH sk- key file, which holds the
// key handle of a credential on a FIDO2 security key instead of a private key. Only a computer the key is plugged into
// signs with it.

// The key types of CreateSecurityKeySSHKey, as ssh-keygen -t names them without "-sk".
const (
	SecurityKeySSHKeyTypeEd25519 = "ed25519"
	SecurityKeySSHKeyTypeECDSA   = "ecdsa"

	defaultSecurityKeySSHUserName = "openssh"
	maxSecurityKeySSHUserNameSize = 64
)

var (
	// ErrSecurityKeySSHKeyNotFound: the connected security keys do not hold the key handle, or its application.
	ErrSecurityKeySSHKeyNotFound = errors.New("the connected security key does not hold this SSH key; connect the security key it was made on")
	// ErrSecurityKeyAlgorithmUnsupported: the security key cannot make the key type asked for (Ed25519 on older keys).
	ErrSecurityKeyAlgorithmUnsupported = errors.New("this security key cannot make Ed25519 SSH keys; choose ECDSA")
	// ErrSecurityKeyPINNotSet: a verify-required key needs the security key's PIN, and the key has none.
	ErrSecurityKeyPINNotSet = errors.New("this security key has no PIN; set one with its maker's tool to require it")
)

// SSHSecurityKeyAuthenticator makes security key SSH keys on a connected security key: the desktop's
// SecurityKeyAuthenticator implements it; the iPhone, whose system offers no SSH application, does not.
type SSHSecurityKeyAuthenticator interface {
	CreateSSHKey(ctx context.Context, request SSHSecurityKeyRequest) (*sshkey.SecurityKey, error)
}

// SSHSecurityKeyRequest asks for a new key as ssh-keygen -t ed25519-sk (or ecdsa-sk) would: KeyType is
// ssh.KeyAlgoSKED25519 or ssh.KeyAlgoSKECDSA256, Application the relying party ID ("ssh:" unless another "ssh:…" one
// is wanted), UserName the resident key's user ("openssh" unless another). IsResident keeps the key on the security key,
// where ssh-keygen -K finds it; IsUserVerificationRequired (verify-required) makes every signature ask for its PIN.
type SSHSecurityKeyRequest struct {
	KeyType                    string
	Application                string
	UserName                   string
	IsResident                 bool
	IsUserVerificationRequired bool
	PIN                        string
}

// CreateSecurityKeySSHKeyRequest is Settings' and hisar's request for a new security key SSH key in a vault. PIN is the
// key's PIN after a first try answered ErrSecurityKeyPINRequired.
type CreateSecurityKeySSHKeyRequest struct {
	VaultID          string `json:"vaultID"`
	Title            string `json:"title"`
	KeyType          string `json:"keyType"`
	IsResident       bool   `json:"isResident"`
	IsPINRequired    bool   `json:"isPINRequired"`
	ResidentUserName string `json:"residentUserName"`
	PIN              string `json:"pin"`
}

// ItemSSHSecurityKey is what an ssh-key item's detail says about a security key SSH key; the key handle stays in the
// item, which ItemDetail never carries whole.
type ItemSSHSecurityKey struct {
	Application     string `json:"application"`
	IsTouchRequired bool   `json:"isTouchRequired"`
	IsPINRequired   bool   `json:"isPINRequired"`
	IsResident      bool   `json:"isResident"`
}

// IsSecurityKeySSHAvailable reports whether this device can make security key SSH keys, and sign with them.
func (s *Service) IsSecurityKeySSHAvailable() bool {
	authenticator, isSSH := s.config.SecurityKeys.(SSHSecurityKeyAuthenticator)
	return isSSH && authenticator != nil && s.config.SecurityKeys.IsAvailable()
}

// CreateSecurityKeySSHKey makes a key on the one connected security key, which waits for a touch (and asks for its PIN
// through ErrSecurityKeyPINRequired), and stores it as an ssh-key item. CancelSecurityKey ends the wait.
func (s *Service) CreateSecurityKeySSHKey(request CreateSecurityKeySSHKeyRequest) (ItemDetail, error) {
	title := strings.TrimSpace(request.Title)
	if title == "" {
		return ItemDetail{}, errors.New("enter a title")
	}
	authenticator, isSSH := s.config.SecurityKeys.(SSHSecurityKeyAuthenticator)
	if !isSSH || !s.config.SecurityKeys.IsAvailable() {
		return ItemDetail{}, errors.New("security key SSH keys can be made only in Hisar on a Mac or Linux computer")
	}
	keyRequest := SSHSecurityKeyRequest{
		Application: sshkey.DefaultSecurityKeyApplication, UserName: defaultSecurityKeySSHUserName,
		IsResident: request.IsResident, IsUserVerificationRequired: request.IsPINRequired, PIN: request.PIN,
	}
	switch strings.ToLower(strings.TrimSpace(request.KeyType)) {
	case "", SecurityKeySSHKeyTypeEd25519:
		keyRequest.KeyType = ssh.KeyAlgoSKED25519
	case SecurityKeySSHKeyTypeECDSA:
		keyRequest.KeyType = ssh.KeyAlgoSKECDSA256
	default:
		return ItemDetail{}, errors.New("choose an Ed25519 or ECDSA security key")
	}
	if userName := strings.TrimSpace(request.ResidentUserName); userName != "" {
		if !request.IsResident {
			return ItemDetail{}, errors.New("only a resident key has a user name")
		}
		if len(userName) > maxSecurityKeySSHUserNameSize || !utf8.ValidString(userName) {
			return ItemDetail{}, errors.New("a resident key's user name can be at most 64 bytes")
		}
		keyRequest.UserName = userName
	}
	if err := s.checkUnlocked(); err != nil {
		return ItemDetail{}, err
	}
	ctx, finish := s.startSecurityKeyCeremony()
	defer finish()
	securityKey, err := authenticator.CreateSSHKey(ctx, keyRequest)
	if err != nil {
		return ItemDetail{}, err
	}
	if securityKey.Type != keyRequest.KeyType || securityKey.Application != keyRequest.Application {
		return ItemDetail{}, errSecurityKeyAnswerMismatch
	}
	material, err := sshkey.BuildSecurityKeyMaterial(securityKey, title)
	if err != nil {
		return ItemDetail{}, err
	}
	return s.saveSSHKey(request.VaultID, title, material)
}

// describeSSHSecurityKey reads what the detail shows of a security key SSH key, or nil for any other item.
func describeSSHSecurityKey(vaultItem *item.Item) *ItemSSHSecurityKey {
	if !vaultItem.IsCategory(item.CategorySSHKey) || !sshkey.IsSecurityKeyType(vaultItem.Overview.KeyType) {
		return nil
	}
	securityKey, err := sshkey.ParseSecurityKey([]byte(vaultItem.Details.PrivateKey))
	if err != nil {
		return nil
	}
	return &ItemSSHSecurityKey{
		Application:     securityKey.Application,
		IsTouchRequired: securityKey.IsUserPresenceRequired(),
		IsPINRequired:   securityKey.IsUserVerificationRequired(),
		IsResident:      securityKey.IsResident(),
	}
}
