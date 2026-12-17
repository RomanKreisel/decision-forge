// Package etag computes bare content hashes used for optimistic locking.
package etag

import (
	"crypto/sha256"
	"fmt"
)

// Compute returns the SHA-256 hex hash of data.
func Compute(data []byte) string {
	hash := sha256.Sum256(data)
	return fmt.Sprintf("%x", hash)
}
