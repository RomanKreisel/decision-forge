package ops

import (
	"strings"
	"testing"

	"github.com/romankreisel/decision-forge/pkg/secrets"
)

func TestSecretStoreFromEnv(t *testing.T) {
	envFor := func(value string) func(string) string {
		return func(name string) string {
			if name == "DF_SECRET_STORE" {
				return value
			}
			return ""
		}
	}

	t.Run("unset defaults to the keyring store", func(t *testing.T) {
		store, err := secretStoreFromEnv(envFor(""))
		if err != nil {
			t.Fatalf("secretStoreFromEnv: %v", err)
		}
		if _, ok := store.(*secrets.KeyringStore); !ok {
			t.Errorf("default store = %T, want *secrets.KeyringStore", store)
		}
	})

	t.Run("explicit keyring selects the keyring store", func(t *testing.T) {
		store, err := secretStoreFromEnv(envFor("keyring"))
		if err != nil {
			t.Fatalf("secretStoreFromEnv: %v", err)
		}
		if _, ok := store.(*secrets.KeyringStore); !ok {
			t.Errorf("store for keyring = %T, want *secrets.KeyringStore", store)
		}
	})

	t.Run("memory selects a volatile store that starts empty", func(t *testing.T) {
		store, err := secretStoreFromEnv(envFor("memory"))
		if err != nil {
			t.Fatalf("secretStoreFromEnv: %v", err)
		}
		memory, ok := store.(*secrets.MemoryStore)
		if !ok {
			t.Fatalf("store for memory = %T, want *secrets.MemoryStore", store)
		}
		if configured, err := memory.IsSet("openrouter"); err != nil || configured {
			t.Errorf("memory store starts with openrouter configured = %v (err %v), want false", configured, err)
		}
		if err := memory.Set("openrouter", "dummy"); err != nil {
			t.Fatalf("memory store Set: %v", err)
		}
		if configured, err := memory.IsSet("openrouter"); err != nil || !configured {
			t.Errorf("memory store after Set reports configured = %v (err %v), want true", configured, err)
		}
	})

	t.Run("unknown value fails with a message naming the value", func(t *testing.T) {
		_, err := secretStoreFromEnv(envFor("memoryy"))
		if err == nil {
			t.Fatal("secretStoreFromEnv accepted an unknown value")
		}
		if !strings.Contains(err.Error(), "memoryy") || !strings.Contains(err.Error(), "keyring") {
			t.Errorf("error %q does not name the invalid value and the valid options", err)
		}
	})
}
