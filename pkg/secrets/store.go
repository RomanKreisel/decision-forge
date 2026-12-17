// Package secrets stores credentials in the operating system keychain. It
// never writes secrets to the project configuration or to disk.
package secrets

import "errors"

// ErrNotFound reports that no secret is stored for the requested account.
var ErrNotFound = errors.New("secret not found")

// Store is the account-scoped secret storage used by the API handlers.
// Implementations must never include the secret value in an error.
type Store interface {
	// Get returns the secret stored for account, or ErrNotFound.
	Get(account string) (string, error)
	// Set stores secret for account, replacing any previous value.
	Set(account, secret string) error
	// Delete removes the secret for account, or returns ErrNotFound.
	Delete(account string) error
	// IsSet reports whether a secret is stored for account.
	IsSet(account string) (bool, error)
}
