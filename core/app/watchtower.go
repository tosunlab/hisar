package app

import (
	"context"
	"time"

	"github.com/tryhisar/hisar/core/breach"
	"github.com/tryhisar/hisar/core/watchtower"
)

// passwordHealthTimeout bounds reading the vaults and the breach check together.
const passwordHealthTimeout = 60 * time.Second

// IsBreachCheckEnabled reports whether Password health checks passwords against known breaches on this device.
func (s *Service) IsBreachCheckEnabled() bool {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	return s.state.IsBreachCheckEnabled
}

// SetBreachCheckEnabled turns the breach check on or off for this device. When on, Password health sends the first
// five characters of each password's SHA-1 hash to haveibeenpwned.com; never a password or a whole hash.
func (s *Service) SetBreachCheckEnabled(isEnabled bool) error {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	s.state.IsBreachCheckEnabled = isEnabled
	return s.state.Save()
}

// GetPasswordHealth reports the reused, weak and, when this device allows the check, breached passwords, and the
// expired or soon-expiring cards and API credentials, in every vault the user can open. It reads the items on the
// device; the report names items and never carries a password.
func (s *Service) GetPasswordHealth() (watchtower.Report, error) {
	return s.getPasswordHealth(context.Background())
}

func (s *Service) getPasswordHealth(ctx context.Context) (watchtower.Report, error) {
	ctx, cancel := context.WithTimeout(ctx, passwordHealthTimeout)
	defer cancel()
	entries, unreadableCount, options, epoch, err := s.collectPasswordHealthEntries(ctx)
	if err != nil {
		return watchtower.Report{}, err
	}
	// The breach check goes over the network, so the service mutex is not held while it runs.
	report := watchtower.Analyze(ctx, entries, options)
	report.UnreadableItemCount = unreadableCount
	if !s.isSessionEpoch(epoch) {
		return watchtower.Report{}, errSessionEnded
	}
	return report, nil
}

// collectPasswordHealthEntries copies the items of every readable vault under the mutex, with the options the device's
// settings give and the session they came from.
func (s *Service) collectPasswordHealthEntries(ctx context.Context) ([]watchtower.Entry, int, watchtower.Options, uint64, error) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if err := s.requireUnlocked(); err != nil {
		return nil, 0, watchtower.Options{}, 0, err
	}
	if _, err := s.loadReadableItemsOfAllVault(ctx); err != nil {
		return nil, 0, watchtower.Options{}, 0, err
	}
	entries := []watchtower.Entry{}
	for vaultID, items := range s.itemsByVaultID {
		vault := s.vaultsByID[vaultID]
		if vault == nil {
			continue
		}
		for index := range items {
			vaultItem := items[index]
			entries = append(entries, watchtower.Entry{VaultID: vaultID, VaultName: vault.Name, Item: &vaultItem})
		}
	}
	unreadableCount := 0
	for _, issues := range s.itemReadIssuesByVaultID {
		unreadableCount += len(issues)
	}
	options := watchtower.Options{Now: s.config.Now()}
	if s.state.IsBreachCheckEnabled {
		options.Breaches = s.getBreachChecker()
	}
	return entries, unreadableCount, options, s.sessionEpoch, nil
}

// getBreachChecker runs under the service mutex.
func (s *Service) getBreachChecker() watchtower.BreachChecker {
	if s.config.BreachChecker != nil {
		return s.config.BreachChecker
	}
	if s.defaultBreachChecker == nil {
		s.defaultBreachChecker = breach.NewClient(nil)
	}
	return s.defaultBreachChecker
}
