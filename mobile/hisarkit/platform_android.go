//go:build android

package hisarkit

import (
	"errors"

	"github.com/tryhisar/hisar/core/apitypes"
)

const (
	platform      = apitypes.PlatformAndroid
	biometricName = "biometric"
	// isServiceAccountApprovalListed is false until the Android screens know service accounts' sign-ins (docs/docs/security/service-accounts.md): its
	// approval sheet would word one as an SSH request. The Mac and iPhone answer them meanwhile.
	isServiceAccountApprovalListed = false
)

var (
	errBiometricUnavailable = errors.New("biometrics are not available; approve with your master password")
	errMacApprovalDisabled  = errors.New("approving Mac requests is turned off in Settings on this phone")
)
