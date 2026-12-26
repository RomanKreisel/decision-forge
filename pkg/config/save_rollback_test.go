package config

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestSaveRollsBackConfigWhenPersonalSettingsWriteFails(t *testing.T) {
	blockedBase := filepath.Join(t.TempDir(), "not-a-directory")
	if err := os.WriteFile(blockedBase, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DECISION_FORGE_USER_CONFIG_DIR", blockedBase)

	t.Run("restores existing config.yml", func(t *testing.T) {
		root := t.TempDir()
		if err := os.MkdirAll(ConfigDir(root), 0o755); err != nil {
			t.Fatal(err)
		}
		original := []byte("version: 1\nadr_dir: docs/adr\n")
		if err := os.WriteFile(ConfigPath(root), original, 0o644); err != nil {
			t.Fatal(err)
		}
		cfg, err := Parse(original, root)
		if err != nil {
			t.Fatal(err)
		}
		cfg.AdrDir = "changed"

		if err := Save(cfg, root); err == nil {
			t.Fatal("Save succeeded with a blocked personal settings directory")
		}
		got, err := os.ReadFile(ConfigPath(root))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, original) {
			t.Fatalf("config.yml after failed save = %q, want original %q", got, original)
		}
	})

	t.Run("removes newly created config.yml", func(t *testing.T) {
		root := t.TempDir()
		cfg := &Config{Version: 1, AdrDir: "docs/adr"}

		if err := Save(cfg, root); err == nil {
			t.Fatal("Save succeeded with a blocked personal settings directory")
		}
		if _, err := os.Stat(ConfigPath(root)); !os.IsNotExist(err) {
			t.Fatalf("new config.yml remains after failed save: %v", err)
		}
	})
}
