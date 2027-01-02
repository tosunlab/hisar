package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/tryhisar/hisar/core/apiclient"
	"github.com/tryhisar/hisar/core/crypt"
	"github.com/tryhisar/hisar/core/session"
)

var (
	ErrBiometricNotReady     = errors.New("unlock with your master password first")
	ErrNoNewAccountUnlockKey = errors.New("turn it on in Settings with your master password")
	ErrBiometricCancelled    = errors.New("biometric authentication was cancelled")
)

type biometricResetError struct {
	message string
	cause   error
}

func (err *biometricResetError) Error() string { return err.message }
func (err *biometricResetError) Unwrap() error { return err.cause }

func buildBiometricContext(accountID string) []byte {
	return []byte("hisar/v1/biometric-unlock:" + accountID)
}

const biometricClockRollbackTolerance = 5 * time.Minute

type biometricPasswordClock struct {
	highestObserved time.Time
	deadline        time.Time
	isExpired       bool
}

// isBiometricReady requires a master password unlock since launch and within the configured interval.
func (s *Service) isBiometricReady() bool {
	if s.config.Biometric == nil || !s.config.Biometric.IsAvailable() || len(s.state.BiometricUnlock) == 0 {
		return false
	}
	if migrator, ok := s.config.Biometric.(BiometricKeyMigrator); ok && !migrator.IsKeyProtected(s.state.AccountID) {
		return false
	}
	if store, ok := s.config.Biometric.(BiometricSessionKeyStore); ok && !store.HasKey(s.state.AccountID) {
		return false
	}
	return s.isPasswordUnlockRecent()
}

// isPasswordUnlockRecent needs the mutex: the master password unlocked Hisar since launch (where the platform requires
// that) and within the password interval, which biometric and security key unlock share.
func (s *Service) isPasswordUnlockRecent() bool {
	if !s.hasPasswordUnlockSinceLaunch && !s.config.IsBiometricAllowedAfterLaunch {
		return false
	}
	now := s.config.Now()
	elapsed := now.Sub(s.state.LastPasswordUnlockAt)
	clock := &s.biometricClock
	if clock.deadline.IsZero() {
		clock.deadline = now.Add(s.config.BiometricPasswordInterval - elapsed)
	}
	if (!clock.highestObserved.IsZero() && now.UTC().Before(clock.highestObserved.UTC().Add(-biometricClockRollbackTolerance))) ||
		elapsed < 0 || elapsed >= s.config.BiometricPasswordInterval || !now.Before(clock.deadline) {
		clock.isExpired = true
	}
	if now.UTC().After(clock.highestObserved.UTC()) {
		clock.highestObserved = now
	}
	if clock.isExpired && !s.state.LastPasswordUnlockAt.IsZero() {
		s.state.LastPasswordUnlockAt = time.Time{}
		s.state.Save()
	}
	return !clock.isExpired
}

func (s *Service) recordPasswordUnlock() {
	s.hasPasswordUnlockSinceLaunch = true
	now := s.config.Now()
	s.biometricClock = biometricPasswordClock{highestObserved: now, deadline: now.Add(s.config.BiometricPasswordInterval)}
	s.state.LastPasswordUnlockAt = now.UTC()
	s.state.Save()
}

// needsSessionBiometricKey reports a biometric unlock whose key, kept only by this process, is gone: the next password
// unlock seals the account unlock key again (rearmSessionBiometricKey).
func (s *Service) needsSessionBiometricKey() bool {
	store, ok := s.config.Biometric.(BiometricSessionKeyStore)
	return ok && len(s.state.BiometricUnlock) > 0 && s.state.AccountID != "" && !store.HasKey(s.state.AccountID)
}

// rearmSessionBiometricKey needs s.mutex and an unlock of the account the state holds: it seals accountUnlockKey with a
// new key the platform keeps for this process only, so biometric unlock works again until Hisar quits. Biometric unlock
// stays on but waits for the next password unlock when that fails.
func (s *Service) rearmSessionBiometricKey(accountUnlockKey []byte) {
	if !s.needsSessionBiometricKey() || len(accountUnlockKey) == 0 {
		return
	}
	wrappingKey := crypt.GenerateKey()
	defer clear(wrappingKey)
	sealed, err := crypt.Seal(wrappingKey, accountUnlockKey, buildBiometricContext(s.state.AccountID))
	if err != nil {
		return
	}
	if err := s.config.Biometric.StoreKey(s.state.AccountID, wrappingKey); err != nil {
		s.biometricSetupError = fmt.Sprintf("could not save the %s key: %v", s.config.BiometricName, err)
		return
	}
	s.biometricSetupRevision++
	s.state.BiometricUnlock = sealed
	s.state.Save()
}

func (s *Service) forgetBiometricUnlock() {
	s.biometricSetupRevision++
	if len(s.state.BiometricUnlock) > 0 && s.config.Biometric != nil && s.state.AccountID != "" {
		s.config.Biometric.DeleteKey(s.state.AccountID)
	}
	s.state.BiometricUnlock = nil
	s.biometricSetupError = ""
}

type biometricSetup struct {
	accountID string
	epoch     uint64
	revision  uint64
}

func (s *Service) snapshotBiometricSetup() (biometricSetup, error) {
	if err := s.requireUnlocked(); err != nil {
		return biometricSetup{}, err
	}
	if s.config.Biometric == nil || !s.config.Biometric.IsAvailable() {
		return biometricSetup{}, fmt.Errorf("%s unlock is not available on this device", s.config.BiometricName)
	}
	return biometricSetup{s.state.AccountID, s.sessionEpoch, s.biometricSetupRevision}, nil
}

func (s *Service) requireBiometricSetup(setup biometricSetup) error {
	if err := s.requireSessionEpoch(setup.epoch); err != nil {
		return err
	}
	if s.state.AccountID != setup.accountID || s.biometricSetupRevision != setup.revision {
		return errSessionEnded
	}
	return nil
}

// EnableBiometricUnlock seals the account unlock key with a new key stored in the OS keychain.
func (s *Service) EnableBiometricUnlock(password string) (Status, error) {
	return s.enableBiometricUnlock(password, false)
}

// EnableNewAccountBiometricUnlock uses an owned copy of the account unlock key kept from sign up.
func (s *Service) EnableNewAccountBiometricUnlock() (Status, error) {
	return s.enableBiometricUnlock("", true)
}

func (s *Service) enableBiometricUnlock(password string, isNewAccount bool) (Status, error) {
	s.mutex.Lock()
	if isNewAccount && (s.kitGrant == nil || len(s.kitGrant.unlockKey) == 0) {
		s.mutex.Unlock()
		return Status{}, ErrNoNewAccountUnlockKey
	}
	setup, err := s.snapshotBiometricSetup()
	if err != nil {
		s.mutex.Unlock()
		return Status{}, err
	}
	server, token, accountCache := s.state.Server, s.state.Token, s.unlockedSession.Cache
	var accountUnlockKey []byte
	if isNewAccount {
		accountUnlockKey = bytes.Clone(s.kitGrant.unlockKey)
	}
	s.mutex.Unlock()
	defer func() { clear(accountUnlockKey) }()

	if !isNewAccount {
		secretKey, err := s.config.SecretKeyStore.LoadSecretKey(setup.accountID)
		if err != nil {
			return Status{}, fmt.Errorf("the Secret Key is missing from the keychain: %w", err)
		}
		passwordBytes := []byte(password)
		defer clear(passwordBytes)
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		client := s.createClient(server)
		client.Token = token
		accountUnlockKey, err = session.DeriveAccountUnlockKey(ctx, client, accountCache, passwordBytes, secretKey)
		if err != nil {
			return Status{}, convertError(err)
		}
	}

	s.biometricMutex.Lock()
	defer s.biometricMutex.Unlock()
	sealed, isStored, setupErr := s.storeBiometricUnlock(setup, accountUnlockKey, fmt.Sprintf("turn on %s unlock for Hisar", s.config.BiometricName))
	s.mutex.Lock()
	defer s.mutex.Unlock()
	err = s.requireBiometricSetup(setup)
	if err == nil {
		err = setupErr
	}
	if err != nil {
		if isStored {
			s.discardStoredBiometricKey(setup.accountID)
		}
		return s.buildStatus(), err
	}
	s.state.BiometricUnlock = sealed
	s.biometricSetupRevision++
	s.biometricSetupError = ""
	s.recordPasswordUnlock()
	if isNewAccount {
		s.dropKitUnlockKey()
	}
	return s.buildStatus(), s.state.Save()
}

// storeBiometricUnlock needs biometricMutex, but never the service mutex while waiting on the OS. isStored reports that
// the keychain now holds the new key, even when err is set. A key the platform keeps in memory only
// (BiometricSessionKeyStore) is stored without a prompt: no OS store needs the finger to take it, and the master
// password the setup took already proves who is there.
func (s *Service) storeBiometricUnlock(setup biometricSetup, accountUnlockKey []byte, reason string) (sealed []byte, isStored bool, err error) {
	check := func() error {
		s.mutex.Lock()
		defer s.mutex.Unlock()
		return s.requireBiometricSetup(setup)
	}
	if err := check(); err != nil {
		return nil, false, err
	}
	if _, isSessionKey := s.config.Biometric.(BiometricSessionKeyStore); reason != "" && !isSessionKey {
		if preparer := s.config.BiometricKeyPreparer; preparer != nil {
			if err := preparer.PrepareStoreKey(setup.accountID); err != nil {
				return nil, false, fmt.Errorf("could not create the biometric unlock key: %w", err)
			}
		}
		if err := s.config.Biometric.Authenticate(reason); err != nil {
			return nil, false, err
		}
	}
	if err := check(); err != nil {
		return nil, false, err
	}
	wrappingKey := crypt.GenerateKey()
	defer clear(wrappingKey)
	sealed, err = crypt.Seal(wrappingKey, accountUnlockKey, buildBiometricContext(setup.accountID))
	if err != nil {
		return nil, false, err
	}
	if err := s.config.Biometric.StoreKey(setup.accountID, wrappingKey); err != nil {
		return nil, false, fmt.Errorf("could not save the %s key: %w", s.config.BiometricName, err)
	}
	if migrator, ok := s.config.Biometric.(BiometricKeyMigrator); ok {
		if err := migrator.MigrateKey(setup.accountID, sealed); err != nil {
			return nil, true, err
		}
	}
	return sealed, true, nil
}

// discardStoredBiometricKey needs both mutexes. It runs when a setup stored a key it does not publish: that key replaced
// the wrapper of any earlier setup, so biometric unlock is turned off rather than left unable to open its sealed state.
func (s *Service) discardStoredBiometricKey(accountID string) {
	if s.state.AccountID == accountID && len(s.state.BiometricUnlock) > 0 {
		s.forgetBiometricUnlock()
		s.state.Save()
		return
	}
	s.config.Biometric.DeleteKey(accountID)
}

func (s *Service) DisableBiometricUnlock() (Status, error) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	s.forgetBiometricUnlock()
	return s.buildStatus(), s.state.Save()
}

func (s *Service) UnlockWithBiometric() (Status, error) {
	return s.unlockWithBiometric(func() error { return s.config.Biometric.Authenticate("unlock Hisar") })
}

// unlockWithBiometric runs authenticate as the biometric check, so the approval window can show it in its own window.
func (s *Service) unlockWithBiometric(authenticate func() error) (Status, error) {
	s.mutex.Lock()
	if !s.state.IsLoggedIn() {
		s.mutex.Unlock()
		return Status{}, ErrSignedOut
	}
	if !s.isBiometricReady() {
		s.mutex.Unlock()
		return Status{}, ErrBiometricNotReady
	}
	server, token, accountID, sealedUnlockKey := s.state.Server, s.state.Token, s.state.AccountID, s.state.BiometricUnlock
	epoch := s.sessionEpoch
	accountCache := s.getCache()
	preparer := s.config.BiometricKeyPreparer
	s.mutex.Unlock()

	s.biometricMutex.Lock()
	defer s.biometricMutex.Unlock()
	accountUnlockKey, err := s.openBiometricUnlockKey(accountID, sealedUnlockKey, epoch, preparer, authenticate)
	if err != nil {
		return Status{}, err
	}
	defer clear(accountUnlockKey)

	apiClient := s.createClient(server)
	apiClient.Token = token
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	unlocked, err := session.UnlockWithAccountUnlockKey(ctx, apiClient, accountCache, accountUnlockKey, accountID)
	if apiclient.IsStatus(err, http.StatusUnauthorized) {
		s.endSignedOutSession(token)
		return s.GetStatus(), nil
	}
	if errors.Is(err, session.ErrBadCredentials) {
		return Status{}, s.resetBiometricAfterFailure(accountID, sealedUnlockKey, session.ErrBadCredentials)
	}
	if err != nil {
		return Status{}, convertError(err)
	}

	s.mutex.Lock()
	defer s.mutex.Unlock()
	if err := s.openUnlockedSession(unlocked, epoch); err != nil {
		return s.buildStatus(), err
	}
	return s.buildStatus(), nil
}

// openBiometricUnlockKey needs biometricMutex: it runs the biometric check and opens the account unlock key that
// sealedUnlockKey keeps for accountID in the session of epoch. A key the OS no longer has turns biometric unlock off.
func (s *Service) openBiometricUnlockKey(accountID string, sealedUnlockKey []byte, epoch uint64, preparer BiometricKeyPreparer, authenticate func() error) ([]byte, error) {
	if !s.isSessionEpoch(epoch) {
		return nil, errUnlockInterrupted
	}
	if preparer != nil {
		if err := preparer.PrepareLoadKey(accountID); err != nil {
			return nil, s.resetBiometricAfterFailure(accountID, sealedUnlockKey, fmt.Errorf("the biometric unlock key can no longer be used: %w", err))
		}
	}
	if err := authenticate(); err != nil {
		return nil, err
	}
	wrappingKey, err := s.config.Biometric.LoadKey(accountID)
	if err != nil {
		if errors.Is(err, ErrBiometricCancelled) {
			return nil, err
		}
		return nil, s.resetBiometricAfterFailure(accountID, sealedUnlockKey, fmt.Errorf("the %s key is missing: %w", s.config.BiometricName, err))
	}
	defer clear(wrappingKey)
	accountUnlockKey, err := crypt.Open(wrappingKey, sealedUnlockKey, buildBiometricContext(accountID))
	if err != nil {
		return nil, s.resetBiometricAfterFailure(accountID, sealedUnlockKey, fmt.Errorf("the %s key does not match", s.config.BiometricName))
	}
	return accountUnlockKey, nil
}

// resetBiometricAfterFailure turns off the biometric unlock that failed, sealedUnlockKey of accountID, unless another
// account or a newer setup replaced it meanwhile.
func (s *Service) resetBiometricAfterFailure(accountID string, sealedUnlockKey []byte, cause error) error {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if s.state.AccountID != accountID || !bytes.Equal(s.state.BiometricUnlock, sealedUnlockKey) {
		return errUnlockInterrupted
	}
	s.forgetBiometricUnlock()
	s.state.Save()
	message := fmt.Sprintf("%s unlock was turned off. Unlock with your master password, then turn it on again in Settings, Security.", s.config.BiometricName)
	if errors.Is(cause, session.ErrBadCredentials) {
		message = "Your master password changed. " + message
	}
	return &biometricResetError{message: message, cause: cause}
}

// SetBiometricKeyPreparer is for apps that create the preparer after the service (hisarkit); it must run right after
// NewService. Not a method, so the UI cannot call it.
func SetBiometricKeyPreparer(s *Service, preparer BiometricKeyPreparer) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	s.config.BiometricKeyPreparer = preparer
}
