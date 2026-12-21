package workspace

import (
	"os"
	"testing"
)

// Isolate personal settings written by tests from the developer's real OS user
// config directory.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "df-userconfig-workspace-")
	if err != nil {
		panic(err)
	}
	_ = os.Setenv("DECISION_FORGE_USER_CONFIG_DIR", dir)
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}
