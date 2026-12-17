package secrets

import (
	"fmt"
	"sync"
)

// MemoryStore is an in-memory Store for tests and for environments without a
// keychain.
type MemoryStore struct {
	mu      sync.RWMutex
	entries map[string]string
}

// NewMemoryStore returns an empty in-memory store.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{entries: make(map[string]string)}
}

// Get returns the secret stored for account.
func (s *MemoryStore) Get(account string) (string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	secret, ok := s.entries[account]
	if !ok {
		return "", fmt.Errorf("read secret for %q: %w", account, ErrNotFound)
	}
	return secret, nil
}

// Set stores secret for account.
func (s *MemoryStore) Set(account, secret string) error {
	if err := requireAccount(account); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.entries == nil {
		s.entries = make(map[string]string)
	}
	s.entries[account] = secret
	return nil
}

// Delete removes the secret stored for account.
func (s *MemoryStore) Delete(account string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.entries[account]; !ok {
		return fmt.Errorf("delete secret for %q: %w", account, ErrNotFound)
	}
	delete(s.entries, account)
	return nil
}

// IsSet reports whether a secret is stored for account.
func (s *MemoryStore) IsSet(account string) (bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	_, ok := s.entries[account]
	return ok, nil
}
