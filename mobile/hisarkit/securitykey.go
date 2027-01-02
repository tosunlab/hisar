package hisarkit

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/tryhisar/hisar/core/app"
)

// SecurityKeyAuthenticator is the iPhone's FIDO2 security key ceremony (AuthenticationServices' security key provider
// with the PRF extension, iOS 26.4 and later), in JSON because gomobile passes no structs:
//
//   - CreateCredential gets app.SecurityKeyCreationRequest and returns app.SecurityKeyCredential, whose authenticator
//     data may instead be the new credential's "attestationObject".
//   - GetAssertion gets app.SecurityKeyAssertionRequest and returns app.SecurityKeyAssertion.
//
// Byte fields are base64, as encoding/json writes them. Each call blocks until the user touched the key (NFC, USB-C or
// Lightning) or cancelled; Cancel ends the one in progress. An error whose message starts with "cancelled:" is a cancel.
type SecurityKeyAuthenticator interface {
	IsAvailable() bool
	GetRelyingPartyID() string
	CreateCredential(requestJSON string) (string, error)
	GetAssertion(requestJSON string) (string, error)
	Cancel()
}

// SetSecurityKeyAuthenticator must run right after New, before any call; where it never runs, security keys are not
// offered (Status.securityKeyAvailable is false).
func (hisar *Hisar) SetSecurityKeyAuthenticator(authenticator SecurityKeyAuthenticator) {
	if authenticator == nil {
		return
	}
	app.SetSecurityKeyAuthenticator(hisar.service, securityKeyAdapter{authenticator: authenticator})
}

type securityKeyAdapter struct {
	authenticator SecurityKeyAuthenticator
}

func (adapter securityKeyAdapter) IsAvailable() bool { return adapter.authenticator.IsAvailable() }

func (adapter securityKeyAdapter) GetRelyingPartyID() string {
	return adapter.authenticator.GetRelyingPartyID()
}

// call runs one ceremony, and cancels it on the platform when ctx ends first.
func (adapter securityKeyAdapter) call(ctx context.Context, request any, answer any, run func(string) (string, error)) error {
	encoded, err := json.Marshal(request)
	if err != nil {
		return err
	}
	stop := context.AfterFunc(ctx, adapter.authenticator.Cancel)
	defer stop()
	result, err := run(string(encoded))
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return convertSecurityKeyError(err)
	}
	return json.Unmarshal([]byte(result), answer)
}

// convertSecurityKeyError turns the Swift side's coded messages into core's errors.
func convertSecurityKeyError(err error) error {
	message := err.Error()
	switch {
	case strings.HasPrefix(message, "cancelled:"):
		return app.ErrSecurityKeyCancelled
	case strings.HasPrefix(message, "not-enrolled:"):
		return app.ErrSecurityKeyNotEnrolled
	case strings.HasPrefix(message, "unsupported:"):
		return app.ErrSecurityKeyUnsupported
	case strings.HasPrefix(message, "already-added:"):
		return app.ErrSecurityKeyAlreadyAdded
	}
	return errors.New(message)
}

func (adapter securityKeyAdapter) CreateCredential(ctx context.Context, request app.SecurityKeyCreationRequest) (app.SecurityKeyCredential, error) {
	// The iPhone hands over the attestation object, whose authenticator data core checks.
	var answer struct {
		app.SecurityKeyCredential
		AttestationObject []byte `json:"attestationObject"`
	}
	if err := adapter.call(ctx, request, &answer, adapter.authenticator.CreateCredential); err != nil {
		return app.SecurityKeyCredential{}, err
	}
	credential := answer.SecurityKeyCredential
	if len(credential.AuthenticatorData) == 0 {
		authenticatorData, err := app.ReadAttestationAuthenticatorData(answer.AttestationObject)
		if err != nil {
			return app.SecurityKeyCredential{}, err
		}
		credential.AuthenticatorData = authenticatorData
	}
	return credential, nil
}

func (adapter securityKeyAdapter) GetAssertion(ctx context.Context, request app.SecurityKeyAssertionRequest) (app.SecurityKeyAssertion, error) {
	var assertion app.SecurityKeyAssertion
	err := adapter.call(ctx, request, &assertion, adapter.authenticator.GetAssertion)
	return assertion, err
}

// ListAllSecurityKey returns the security keys that unlock this iPhone, a JSON array of app.SecurityKeySummary.
func (hisar *Hisar) ListAllSecurityKey() (string, error) {
	return encodeJSON(hisar.service.ListSecurityKeys())
}

// AddSecurityKey returns the added app.SecurityKeySummary as JSON. iOS asks for the key's PIN itself.
func (hisar *Hisar) AddSecurityKey(password, name string) (string, error) {
	defer releaseMemory()
	return encodeJSON(markSecurityKeyCancel(hisar.service.AddSecurityKey(password, name, "")))
}

func (hisar *Hisar) RenameSecurityKey(id, name string) (string, error) {
	return encodeJSON(hisar.service.RenameSecurityKey(id, name))
}

// RemoveSecurityKey returns app.Status as JSON.
func (hisar *Hisar) RemoveSecurityKey(id string) (string, error) {
	return encodeJSON(hisar.service.RemoveSecurityKey(id))
}

// UnlockWithSecurityKey returns app.Status as JSON.
func (hisar *Hisar) UnlockWithSecurityKey() (string, error) {
	defer releaseMemory()
	if err := app.ReloadExactHostMatch(hisar.service); err != nil {
		return "", err
	}
	return encodeJSON(markSecurityKeyCancel(hisar.service.UnlockWithSecurityKey("")))
}

func (hisar *Hisar) CancelSecurityKey() {
	hisar.service.CancelSecurityKey()
}

// securityKeyCancelledCode prefixes a cancelled security key check, so Swift shows no error for it
// (BackendError.securityKeyCancelled).
const securityKeyCancelledCode = "security-key-cancelled: "

func markSecurityKeyCancel[Value any](value Value, err error) (Value, error) {
	if errors.Is(err, app.ErrSecurityKeyCancelled) {
		return value, errors.New(securityKeyCancelledCode + err.Error())
	}
	return value, err
}
