package secrets

import (
	"errors"
	"fmt"

	"github.com/zalando/go-keyring"
)

// KeyringStore stores secrets in the OS credential store through go-keyring.
// The service name is fixed per store; the account is supplied per call.
type KeyringStore struct {
	service string
}

// NewKeyringStore returns a Store backed by the OS keychain under service.
func NewKeyringStore(service string) *KeyringStore {
	return &KeyringStore{service: service}
}

// Get returns the secret stored for account.
func (s *KeyringStore) Get(account string) (string, error) {
	if err := requireAccount(account); err != nil {
		return "", err
	}
	secret, err := keyring.Get(s.service, account)
	if err != nil {
		if errors.Is(err, keyring.ErrNotFound) {
			return "", fmt.Errorf("read keychain entry for %q: %w", account, ErrNotFound)
		}
		return "", fmt.Errorf("read keychain entry for %q: %w", account, err)
	}
	return secret, nil
}

// Set stores secret for account.
func (s *KeyringStore) Set(account, secret string) error {
	if err := requireAccount(account); err != nil {
		return err
	}
	if err := keyring.Set(s.service, account, secret); err != nil {
		return fmt.Errorf("write keychain entry for %q: %w", account, err)
	}
	return nil
}

// Delete removes the secret stored for account.
func (s *KeyringStore) Delete(account string) error {
	if err := requireAccount(account); err != nil {
		return err
	}
	if err := keyring.Delete(s.service, account); err != nil {
		if errors.Is(err, keyring.ErrNotFound) {
			return fmt.Errorf("delete keychain entry for %q: %w", account, ErrNotFound)
		}
		return fmt.Errorf("delete keychain entry for %q: %w", account, err)
	}
	return nil
}

// IsSet reports whether a secret is stored for account.
func (s *KeyringStore) IsSet(account string) (bool, error) {
	if _, err := s.Get(account); err != nil {
		if errors.Is(err, ErrNotFound) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func requireAccount(account string) error {
	if account == "" {
		return errors.New("secret account is required")
	}
	return nil
}
