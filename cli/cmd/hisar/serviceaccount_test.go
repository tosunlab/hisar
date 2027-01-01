package main

import (
	"context"
	"errors"
	"flag"
	"slices"
	"strings"
	"testing"

	"github.com/tryhisar/hisar/core/session"
)

func TestServiceAccountRunsOnlyReadingCommands(t *testing.T) {
	for _, name := range []string{"read", "run", "get", "ls", "vaults", "whoami", "generate"} {
		if err := refuseAsServiceAccount(name); err != nil {
			t.Errorf("%s refused: %v", name, err)
		}
	}
	for _, selected := range commands {
		if slices.Contains(serviceAccountCommandNames, selected.name) {
			continue
		}
		err := refuseAsServiceAccount(selected.name)
		if err == nil || !strings.Contains(err.Error(), "HISAR_SERVICE_ACCOUNT_TOKEN") {
			t.Errorf("%s: %v", selected.name, err)
		}
	}
}

func TestServiceAccountBackendRefusesChanges(t *testing.T) {
	var access backend = &serviceAccountBackend{token: "unused"}
	ctx := context.Background()
	if err := access.saveItem(ctx, "vault", nil); !errors.Is(err, session.ErrServiceAccountReadOnly) {
		t.Errorf("save: %v", err)
	}
	if err := access.deleteItem(ctx, "vault", "item"); !errors.Is(err, session.ErrServiceAccountReadOnly) {
		t.Errorf("delete: %v", err)
	}
	if _, err := access.shareVault(ctx, "vault", "a@example.com", "reader"); !errors.Is(err, session.ErrServiceAccountReadOnly) {
		t.Errorf("share: %v", err)
	}
	if _, err := access.createServiceAccount(ctx, "nested", 1, false); !errors.Is(err, session.ErrServiceAccountReadOnly) {
		t.Errorf("create a service account: %v", err)
	}
}

func TestServiceAccountCommandNeedsAnAction(t *testing.T) {
	if err := runServiceAccount(context.Background(), &serviceAccountBackend{}, flag.NewFlagSet("service-account", flag.ContinueOnError), nil); !errors.Is(err, errUsage) {
		t.Errorf("no action: %v", err)
	}
}

func TestRunKeepsTheServiceAccountTokenFromTheCommand(t *testing.T) {
	kept := removeServiceAccountToken([]string{"HOME=/home/ci", "HISAR_SERVICE_ACCOUNT_TOKEN=hisar_sa1.secret", "HISAR_SERVICE_ACCOUNT_TOKEN_NOTE=kept"})
	if !slices.Equal(kept, []string{"HOME=/home/ci", "HISAR_SERVICE_ACCOUNT_TOKEN_NOTE=kept"}) {
		t.Errorf("kept %q", kept)
	}
}
