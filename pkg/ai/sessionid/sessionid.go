// Package sessionid derives stable provider session IDs for non-conversation
// work. The chat conversation keeps its own persisted session; previews and
// background AI jobs use IDs scoped to the content they process so provider
// routing and prompt caching see a coherent workload.
package sessionid

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strings"
)

const prefix = "ses_"

// ADR returns a stable session ID for one ADR, used by the single-ADR preview.
// An empty ID returns "".
func ADR(uuid string) string {
	normalized := normalize(uuid)
	if normalized == "" {
		return ""
	}
	return prefix + strings.ReplaceAll(normalized, "-", "")
}

// ADRs returns a stable session ID for a set of ADR IDs. The IDs are
// deduplicated and sorted before hashing, so retries of the same summary batch
// or search candidate set reuse the same session.
func ADRs(ids []string) string {
	seen := make(map[string]bool, len(ids))
	normalized := make([]string, 0, len(ids))
	for _, id := range ids {
		value := normalize(id)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		normalized = append(normalized, value)
	}
	if len(normalized) == 0 {
		return ""
	}
	sort.Strings(normalized)
	digest := sha256.Sum256([]byte(strings.Join(normalized, "\n")))
	return prefix + hex.EncodeToString(digest[:16])
}

// Content returns a stable session ID for one content-scoped task that is not
// tied to an ADR ID, such as a draft label suggestion. The kind keeps unrelated
// tasks apart; every part is normalized before hashing so retries over the same
// content reuse the session. All parts empty still produces a stable ID for
// the kind.
func Content(kind string, parts ...string) string {
	digest := sha256.New()
	writePart := func(value string) {
		digest.Write([]byte(normalize(value)))
		digest.Write([]byte{0})
	}
	writePart(kind)
	for _, part := range parts {
		writePart(part)
	}
	return prefix + hex.EncodeToString(digest.Sum(nil)[:16])
}

func normalize(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}
