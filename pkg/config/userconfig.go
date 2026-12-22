package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/romankreisel/decision-forge/pkg/fsutil"
	"gopkg.in/yaml.v3"
)

// ErrMissingProjectID reports that a project config has no project_id, so
// per-user settings cannot be keyed to the project.
var ErrMissingProjectID = errors.New("project_id is missing from config.yml")

// UserConfigBaseDir returns the app-owned user settings root for this operating
// system. Per-project settings live in a directory named after the project's
// stable project_id below it, so clones and worktrees with the same project_id
// share personal settings. The directory is outside any repository and never
// committed.
//
// DECISION_FORGE_USER_CONFIG_DIR overrides the root (used by tests and packaged
// runs that need isolated user state).
func UserConfigBaseDir() (string, error) {
	if override := strings.TrimSpace(os.Getenv("DECISION_FORGE_USER_CONFIG_DIR")); override != "" {
		abs, err := filepath.Abs(override)
		if err != nil {
			return "", fmt.Errorf("resolve user config override: %w", err)
		}
		return filepath.Clean(abs), nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("resolve user config directory: %w", err)
	}
	appDir := "decision-forge"
	if runtime.GOOS == "windows" {
		appDir = "DecisionForge"
	}
	return filepath.Join(base, appDir, "settings"), nil
}

// UserConfigDir returns the per-project user settings directory for projectID.
func UserConfigDir(projectID string) (string, error) {
	id := strings.TrimSpace(projectID)
	if id == "" {
		return "", ErrMissingProjectID
	}
	if id == "." || id == ".." || strings.ContainsAny(id, `/\:`) || filepath.Base(id) != id {
		return "", fmt.Errorf("invalid project_id %q", projectID)
	}
	base, err := UserConfigBaseDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, id), nil
}

// ProjectID returns the stable project UUID stored in config.yml. It returns
// an empty string when the key is absent; callers that require an ID should
// check for ErrMissingProjectID.
func ProjectID(projectRoot string) (string, error) {
	if err := ValidateStateRoot(projectRoot); err != nil {
		return "", err
	}
	data, err := fsutil.ReadFileWithinRoot(projectRoot, ConfigPath(projectRoot))
	if err != nil {
		return "", fmt.Errorf("read config: %w", err)
	}
	var doc struct {
		ProjectID string `yaml:"project_id"`
	}
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return "", fmt.Errorf("parse config: %w", err)
	}
	return strings.TrimSpace(doc.ProjectID), nil
}

// personalFileLocation resolves a file inside the per-project user settings
// directory. The user config base is the fsutil root so symlinks and junctions
// below it (including a linked project directory) are rejected.
func personalFileLocation(projectID, name string) (base, dir, path string, err error) {
	base, err = UserConfigBaseDir()
	if err != nil {
		return "", "", "", err
	}
	dir, err = UserConfigDir(projectID)
	if err != nil {
		return "", "", "", err
	}
	return base, dir, filepath.Join(dir, name), nil
}

func readPersonalFile(projectID, name string) ([]byte, error) {
	base, _, path, err := personalFileLocation(projectID, name)
	if err != nil {
		return nil, err
	}
	data, err := fsutil.ReadFileWithinRoot(base, path)
	if err != nil {
		return nil, err
	}
	return data, nil
}

func writePersonalFile(projectID, name string, data []byte) error {
	base, dir, path, err := personalFileLocation(projectID, name)
	if err != nil {
		return err
	}
	if err := fsutil.MkdirAllWithinRoot(base, dir, 0o755); err != nil {
		return fmt.Errorf("create user settings directory: %w", err)
	}
	if err := fsutil.WriteFileAtomicWithinRoot(base, path, data, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", name, err)
	}
	return nil
}

// AISettingsPath returns the personal AI settings file for the project at
// projectRoot. It lives in the OS user config directory keyed by project_id,
// never inside the repository.
func AISettingsPath(projectRoot string) (string, error) {
	id, err := ProjectID(projectRoot)
	if err != nil {
		return "", err
	}
	if id == "" {
		return "", ErrMissingProjectID
	}
	_, _, path, err := personalFileLocation(id, "ai-settings.yml")
	return path, err
}

// ReadAISettingsFile returns the raw personal AI settings file for projectRoot.
func ReadAISettingsFile(projectRoot string) ([]byte, error) {
	id, err := ProjectID(projectRoot)
	if err != nil {
		return nil, err
	}
	if id == "" {
		return nil, ErrMissingProjectID
	}
	return readPersonalFile(id, "ai-settings.yml")
}
