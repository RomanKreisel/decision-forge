package secrets

import "strings"

// GlobalAIKeyAccount is the keychain account for a per-user provider key.
// Existing keys use the bare provider name, so this helper intentionally keeps
// that format unchanged.
func GlobalAIKeyAccount(provider string) string {
	return strings.TrimSpace(provider)
}

// ProjectAIKeyAccount is the keychain account for one project's provider key.
// The project UUID makes each project's key distinct while the provider suffix
// keeps multiple providers independent.
func ProjectAIKeyAccount(projectID, provider string) string {
	return "project:" + strings.TrimSpace(projectID) + ":" + strings.TrimSpace(provider)
}

// WebSearchKeyAccount is the keychain account for one project's web-search
// provider key. The project UUID keeps each project's key distinct; the
// process-wide TAVILY_API_KEY environment fallback carries no project ID.
func WebSearchKeyAccount(projectID, provider string) string {
	return "project:" + strings.TrimSpace(projectID) + ":" + strings.TrimSpace(provider)
}
