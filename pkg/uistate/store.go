// Package uistate owns one project's UI preference file in the OS user config
// directory, keyed by project_id and never inside the repository. Preferences
// live there because the local web UI uses an ephemeral port and therefore a
// new browser origin on every run, which would reset origin-scoped storage such
// as localStorage.
package uistate

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/romankreisel/decision-forge/pkg/config"
	"github.com/romankreisel/decision-forge/pkg/fsutil"
	"gopkg.in/yaml.v3"
)

// storeMu serializes read-modify-write cycles across all Store instances in
// the process; the API creates a lightweight Store per request, so a mutex on
// the Store struct alone would not protect concurrent PATCH calls.
var storeMu sync.Mutex

// Defaults are the preference values used when the file or a key is missing.
const (
	DefaultTheme      = "system"
	DefaultLanguage   = "auto"
	DefaultEditorMode = "wysiwyg"
	DefaultEditorTab  = "write"
	DefaultChatMode   = "edit"
	DefaultReviewMode = "blocks"
)

// Allowed values per preference. They mirror the SPA preference types and the
// chat mode contract.
var (
	Themes      = []string{"system", "light", "dark"}
	Languages   = []string{"auto", "en", "de"}
	EditorModes = []string{"markdown", "wysiwyg"}
	EditorTabs  = []string{"write", "preview"}
	ChatModes   = []string{"read", "edit"}
	ReviewModes = []string{"blocks", "file"}
)

// State is the complete UI preference set.
type State struct {
	Theme      string `yaml:"theme" json:"theme"`
	Language   string `yaml:"language" json:"language"`
	EditorMode string `yaml:"editorMode" json:"editorMode"`
	EditorTab  string `yaml:"editorTab" json:"editorTab"`
	ChatMode   string `yaml:"chatMode" json:"chatMode"`
	ReviewMode string `yaml:"reviewMode" json:"reviewMode"`
	// Collapse state of the two AI-generated reading surfaces.
	AdrPreviewCollapsed   bool `yaml:"adrPreviewCollapsed" json:"adrPreviewCollapsed"`
	SearchAnswerCollapsed bool `yaml:"searchAnswerCollapsed" json:"searchAnswerCollapsed"`
	// Collapse state of the single-ADR table of contents.
	AdrTocCollapsed bool `yaml:"adrTocCollapsed" json:"adrTocCollapsed"`
}

// Defaults returns the fallback preference set.
func Defaults() State {
	return State{
		Theme:                 DefaultTheme,
		Language:              DefaultLanguage,
		EditorMode:            DefaultEditorMode,
		EditorTab:             DefaultEditorTab,
		ChatMode:              DefaultChatMode,
		ReviewMode:            DefaultReviewMode,
		AdrPreviewCollapsed:   false,
		SearchAnswerCollapsed: false,
		AdrTocCollapsed:       true,
	}
}

// Patch carries only the preferences a client wants to change. A nil field is
// left untouched.
type Patch struct {
	Theme                 *string
	Language              *string
	EditorMode            *string
	EditorTab             *string
	ChatMode              *string
	ReviewMode            *string
	AdrPreviewCollapsed   *bool
	SearchAnswerCollapsed *bool
	AdrTocCollapsed       *bool
}

// ErrInvalidValue reports a preference outside its allowed set. It maps to a
// 400 at the API boundary.
var ErrInvalidValue = errors.New("invalid ui-state value")

// Dir returns the per-project user settings directory for UI preferences.
func Dir(projectRoot string) (string, error) {
	id, err := config.ProjectID(projectRoot)
	if err != nil {
		return "", err
	}
	if id == "" {
		return "", config.ErrMissingProjectID
	}
	return config.UserConfigDir(id)
}

// Path returns the YAML preference file path in the OS user config directory.
func Path(projectRoot string) (string, error) {
	dir, err := Dir(projectRoot)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "ui-state.yml"), nil
}

// location resolves the user-config base (fsutil root), project directory, and
// preference file. Keeping the base as the fsutil root rejects symlinks or
// junctions below it, including a linked project settings directory.
func (s *Store) location() (base, dir, path string, err error) {
	id, err := config.ProjectID(s.projectRoot)
	if err != nil {
		return "", "", "", err
	}
	if id == "" {
		return "", "", "", config.ErrMissingProjectID
	}
	base, err = config.UserConfigBaseDir()
	if err != nil {
		return "", "", "", err
	}
	dir, err = config.UserConfigDir(id)
	if err != nil {
		return "", "", "", err
	}
	return base, dir, filepath.Join(dir, "ui-state.yml"), nil
}

// Store reads and writes one project's UI preferences.
type Store struct {
	projectRoot string
}

// NewStore returns the store for a project root.
func NewStore(projectRoot string) *Store {
	return &Store{projectRoot: projectRoot}
}

// Load returns the persisted preferences. A missing, unreadable, or malformed
// file returns the defaults; an invalid field falls back to that field's
// default and is never written through by this call.
func (s *Store) Load() (State, error) {
	storeMu.Lock()
	defer storeMu.Unlock()
	mapping, err := s.readMapping()
	if err != nil {
		if errors.Is(err, fsutil.ErrUnsafePath) || errors.Is(err, config.ErrMissingProjectID) {
			return Defaults(), err
		}
		return Defaults(), nil
	}
	return stateFromMapping(mapping), nil
}

// Patch merges the provided fields into the file, preserving unknown keys and
// comments, then returns the complete persisted state. An invalid provided
// value is refused without writing anything.
func (s *Store) Patch(patch Patch) (State, error) {
	if err := validatePatch(patch); err != nil {
		return State{}, err
	}
	storeMu.Lock()
	defer storeMu.Unlock()
	base, dir, path, err := s.location()
	if err != nil {
		return State{}, err
	}
	mapping, err := s.readMapping()
	if err != nil {
		return State{}, err
	}
	values := []struct {
		key   string
		value *string
	}{
		{key: "theme", value: patch.Theme},
		{key: "language", value: patch.Language},
		{key: "editorMode", value: patch.EditorMode},
		{key: "editorTab", value: patch.EditorTab},
		{key: "chatMode", value: patch.ChatMode},
		{key: "reviewMode", value: patch.ReviewMode},
	}
	for _, entry := range values {
		if entry.value == nil {
			continue
		}
		if err := setMappingValue(mapping, entry.key, *entry.value); err != nil {
			return State{}, err
		}
	}
	for _, entry := range []struct {
		key   string
		value *bool
	}{
		{key: "adrPreviewCollapsed", value: patch.AdrPreviewCollapsed},
		{key: "searchAnswerCollapsed", value: patch.SearchAnswerCollapsed},
		{key: "adrTocCollapsed", value: patch.AdrTocCollapsed},
	} {
		if entry.value == nil {
			continue
		}
		if err := setMappingBool(mapping, entry.key, *entry.value); err != nil {
			return State{}, err
		}
	}
	data, err := yaml.Marshal(mapping)
	if err != nil {
		return State{}, fmt.Errorf("marshal ui-state: %w", err)
	}
	if err := fsutil.MkdirAllWithinRoot(base, dir, 0o755); err != nil {
		return State{}, fmt.Errorf("create ui-state directory: %w", err)
	}
	if err := fsutil.WriteFileAtomicWithinRoot(base, path, data, 0o644); err != nil {
		return State{}, fmt.Errorf("write ui-state: %w", err)
	}
	return stateFromMapping(mapping), nil
}

func validatePatch(patch Patch) error {
	checks := []struct {
		field   string
		value   *string
		allowed []string
	}{
		{field: "theme", value: patch.Theme, allowed: Themes},
		{field: "language", value: patch.Language, allowed: Languages},
		{field: "editorMode", value: patch.EditorMode, allowed: EditorModes},
		{field: "editorTab", value: patch.EditorTab, allowed: EditorTabs},
		{field: "chatMode", value: patch.ChatMode, allowed: ChatModes},
		{field: "reviewMode", value: patch.ReviewMode, allowed: ReviewModes},
	}
	for _, check := range checks {
		if check.value == nil {
			continue
		}
		if !slices.Contains(check.allowed, *check.value) {
			return fmt.Errorf("%w: %s=%q (allowed: %s)", ErrInvalidValue, check.field, *check.value, strings.Join(check.allowed, ", "))
		}
	}
	return nil
}

func (s *Store) readMapping() (*yaml.Node, error) {
	base, _, path, err := s.location()
	if err != nil {
		return nil, err
	}
	data, err := fsutil.ReadFileWithinRoot(base, path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &yaml.Node{Kind: yaml.MappingNode}, nil
		}
		return nil, fmt.Errorf("read ui-state: %w", err)
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		// A malformed preference file is replaced by defaults on the next
		// patch instead of blocking the UI.
		return &yaml.Node{Kind: yaml.MappingNode}, nil
	}
	node := &doc
	if doc.Kind == yaml.DocumentNode {
		if len(doc.Content) == 0 {
			return &yaml.Node{Kind: yaml.MappingNode}, nil
		}
		node = doc.Content[0]
	}
	if node.Kind != yaml.MappingNode {
		return &yaml.Node{Kind: yaml.MappingNode}, nil
	}
	return node, nil
}

func stateFromMapping(mapping *yaml.Node) State {
	state := Defaults()
	if value, ok := mappingValue(mapping, "theme"); ok && slices.Contains(Themes, value) {
		state.Theme = value
	}
	if value, ok := mappingValue(mapping, "language"); ok && slices.Contains(Languages, value) {
		state.Language = value
	}
	if value, ok := mappingValue(mapping, "editorMode"); ok && slices.Contains(EditorModes, value) {
		state.EditorMode = value
	}
	if value, ok := mappingValue(mapping, "editorTab"); ok && slices.Contains(EditorTabs, value) {
		state.EditorTab = value
	}
	if value, ok := mappingValue(mapping, "chatMode"); ok && slices.Contains(ChatModes, value) {
		state.ChatMode = value
	}
	if value, ok := mappingValue(mapping, "reviewMode"); ok && slices.Contains(ReviewModes, value) {
		state.ReviewMode = value
	}
	if value, ok := mappingBool(mapping, "adrPreviewCollapsed"); ok {
		state.AdrPreviewCollapsed = value
	}
	if value, ok := mappingBool(mapping, "searchAnswerCollapsed"); ok {
		state.SearchAnswerCollapsed = value
	}
	if value, ok := mappingBool(mapping, "adrTocCollapsed"); ok {
		state.AdrTocCollapsed = value
	}
	return state
}

func mappingValue(mapping *yaml.Node, key string) (string, bool) {
	if mapping == nil || mapping.Kind != yaml.MappingNode {
		return "", false
	}
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == key {
			return mapping.Content[i+1].Value, true
		}
	}
	return "", false
}

func mappingBool(mapping *yaml.Node, key string) (bool, bool) {
	value, ok := mappingValue(mapping, key)
	if !ok {
		return false, false
	}
	switch strings.TrimSpace(strings.ToLower(value)) {
	case "true":
		return true, true
	case "false":
		return false, true
	default:
		return false, false
	}
}

func setMappingBool(mapping *yaml.Node, key string, value bool) error {
	node := &yaml.Node{}
	if err := node.Encode(value); err != nil {
		return fmt.Errorf("encode ui-state value %q: %w", key, err)
	}
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value != key {
			continue
		}
		old := mapping.Content[i+1]
		node.HeadComment = old.HeadComment
		node.LineComment = old.LineComment
		node.FootComment = old.FootComment
		mapping.Content[i+1] = node
		return nil
	}
	mapping.Content = append(mapping.Content, &yaml.Node{
		Kind:  yaml.ScalarNode,
		Tag:   "!!str",
		Value: key,
	}, node)
	return nil
}

func setMappingValue(mapping *yaml.Node, key, value string) error {
	node := &yaml.Node{}
	if err := node.Encode(value); err != nil {
		return fmt.Errorf("encode ui-state value %q: %w", key, err)
	}
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value != key {
			continue
		}
		old := mapping.Content[i+1]
		node.HeadComment = old.HeadComment
		node.LineComment = old.LineComment
		node.FootComment = old.FootComment
		mapping.Content[i+1] = node
		return nil
	}
	mapping.Content = append(mapping.Content, &yaml.Node{
		Kind:  yaml.ScalarNode,
		Tag:   "!!str",
		Value: key,
	}, node)
	return nil
}
