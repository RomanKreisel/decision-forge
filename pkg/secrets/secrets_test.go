package secrets

import (
	"errors"
	"os"
	"strings"
	"testing"
)

func TestMemoryStore_RoundTripPerAccount(t *testing.T) {
	store := NewMemoryStore()
	if err := store.Set("openrouter", "secret-a"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if err := store.Set("other", "secret-b"); err != nil {
		t.Fatalf("Set other: %v", err)
	}

	got, err := store.Get("openrouter")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got != "secret-a" {
		t.Errorf("Get = %q, want secret-a", got)
	}
	got, err = store.Get("other")
	if err != nil {
		t.Fatalf("Get other: %v", err)
	}
	if got != "secret-b" {
		t.Errorf("Get other = %q, want secret-b", got)
	}
}

func TestMemoryStore_SetDeleteIsSet(t *testing.T) {
	store := NewMemoryStore()

	set, err := store.IsSet("openrouter")
	if err != nil {
		t.Fatalf("IsSet: %v", err)
	}
	if set {
		t.Fatal("IsSet = true for an empty store")
	}

	if err := store.Set("openrouter", "secret"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	set, err = store.IsSet("openrouter")
	if err != nil {
		t.Fatalf("IsSet: %v", err)
	}
	if !set {
		t.Fatal("IsSet = false after Set")
	}

	if err := store.Delete("openrouter"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	set, err = store.IsSet("openrouter")
	if err != nil {
		t.Fatalf("IsSet: %v", err)
	}
	if set {
		t.Fatal("IsSet = true after Delete")
	}
}

func TestMemoryStore_MissingReturnsErrNotFound(t *testing.T) {
	store := NewMemoryStore()

	if _, err := store.Get("openrouter"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get error = %v, want ErrNotFound", err)
	}
	if err := store.Delete("openrouter"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Delete error = %v, want ErrNotFound", err)
	}
}

func TestMemoryStore_ErrorsDoNotIncludeSecret(t *testing.T) {
	store := NewMemoryStore()
	if err := store.Set("openrouter", "super-secret-value"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	err := store.Delete("missing")
	if err == nil {
		t.Fatal("Delete succeeded for a missing account")
	}
	if strings.Contains(err.Error(), "super-secret-value") {
		t.Errorf("error leaks the secret: %v", err)
	}
}

// TestKeyringStore_RoundTrip only runs when a real keychain test is explicitly
// enabled; it never touches the user's OpenRouter entry.
func TestKeyringStore_RoundTrip(t *testing.T) {
	if os.Getenv("DECISIONFORGE_KEYRING_TEST") != "1" {
		t.Skip("set DECISIONFORGE_KEYRING_TEST=1 to exercise the real OS keychain")
	}
	store := NewKeyringStore("decisionforge-test")
	account := "test-account"
	t.Cleanup(func() {
		_ = store.Delete(account)
	})
	_ = store.Delete(account)

	if set, err := store.IsSet(account); err != nil {
		t.Fatalf("IsSet: %v", err)
	} else if set {
		t.Fatal("IsSet = true for a fresh test account")
	}

	if err := store.Set(account, "secret-value"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	got, err := store.Get(account)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got != "secret-value" {
		t.Errorf("Get = %q, want secret-value", got)
	}
	if err := store.Delete(account); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if set, err := store.IsSet(account); err != nil {
		t.Fatalf("IsSet: %v", err)
	} else if set {
		t.Fatal("IsSet = true after Delete")
	}
}

func TestKeyringStore_MissingReturnsErrNotFound(t *testing.T) {
	if os.Getenv("DECISIONFORGE_KEYRING_TEST") != "1" {
		t.Skip("set DECISIONFORGE_KEYRING_TEST=1 to exercise the real OS keychain")
	}
	store := NewKeyringStore("decisionforge-test")
	account := "definitely-missing-" + t.Name()
	_ = store.Delete(account)

	if _, err := store.Get(account); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get error = %v, want ErrNotFound", err)
	}
	if err := store.Delete(account); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Delete error = %v, want ErrNotFound", err)
	}
}
