package ops

import (
	"errors"
	"strings"
	"testing"

	"github.com/romankreisel/decision-forge/pkg/config"
	"github.com/romankreisel/decision-forge/pkg/secrets"
)

type failingSecretStore struct {
	getErr error
}

func (s failingSecretStore) Get(string) (string, error) { return "", s.getErr }
func (s failingSecretStore) Set(string, string) error   { return nil }
func (s failingSecretStore) Delete(string) error        { return nil }
func (s failingSecretStore) IsSet(string) (bool, error) { return false, nil }

func TestProviderKeyFromStoreReturnsKeychainOperationalError(t *testing.T) {
	t.Setenv("OPENROUTER_API_KEY", "env-fallback-key")
	cfg := &config.Config{}
	key, err := providerKeyFromStore(cfg, config.ProviderOpenRouter, failingSecretStore{
		getErr: errors.New("keychain is locked"),
	})
	if err == nil || !strings.Contains(err.Error(), "keychain is locked") {
		t.Fatalf("providerKeyFromStore error = %v, want keychain operational error", err)
	}
	if key != "" {
		t.Fatalf("providerKeyFromStore key = %q, want no environment fallback on keychain failure", key)
	}
}

func TestProviderKeyFromStoreFallsBackOnlyWhenEntryMissing(t *testing.T) {
	t.Setenv("OPENROUTER_API_KEY", "env-fallback-key")
	cfg := &config.Config{}
	key, err := providerKeyFromStore(cfg, config.ProviderOpenRouter, failingSecretStore{
		getErr: secrets.ErrNotFound,
	})
	if err != nil {
		t.Fatalf("providerKeyFromStore(ErrNotFound): %v", err)
	}
	if key != "env-fallback-key" {
		t.Fatalf("providerKeyFromStore key = %q, want environment fallback for a missing entry", key)
	}
}
