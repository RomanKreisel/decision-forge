//go:build windows

package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestEffectiveUIMode(t *testing.T) {
	cases := []struct {
		name       string
		preference string
		edgePath   string
		want       string
	}{
		{name: "absent defaults to Edge when available", preference: "", edgePath: `C:\Edge\msedge.exe`, want: uiModeEdgeApp},
		{name: "absent defaults to browser without Edge", preference: "", edgePath: "", want: uiModeBrowser},
		{name: "browser preference wins with Edge", preference: uiModeBrowser, edgePath: `C:\Edge\msedge.exe`, want: uiModeBrowser},
		{name: "browser preference wins without Edge", preference: uiModeBrowser, edgePath: "", want: uiModeBrowser},
		{name: "edge preference with Edge", preference: uiModeEdgeApp, edgePath: `C:\Edge\msedge.exe`, want: uiModeEdgeApp},
		{name: "edge preference falls back without Edge", preference: uiModeEdgeApp, edgePath: "", want: uiModeBrowser},
		{name: "invalid preference defaults to Edge when available", preference: "weird", edgePath: `C:\Edge\msedge.exe`, want: uiModeEdgeApp},
		{name: "invalid preference defaults to browser without Edge", preference: "weird", edgePath: "", want: uiModeBrowser},
		{name: "whitespace preference", preference: " browser ", edgePath: `C:\Edge\msedge.exe`, want: uiModeBrowser},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := effectiveUIMode(tc.preference, tc.edgePath); got != tc.want {
				t.Errorf("effectiveUIMode(%q, %q) = %q, want %q", tc.preference, tc.edgePath, got, tc.want)
			}
		})
	}
}

func TestToggledUIMode(t *testing.T) {
	edge := `C:\Edge\msedge.exe`
	cases := []struct {
		name       string
		preference string
		edgePath   string
		want       string
	}{
		{name: "default Edge toggles to browser", preference: "", edgePath: edge, want: uiModeBrowser},
		{name: "browser toggles to Edge", preference: uiModeBrowser, edgePath: edge, want: uiModeEdgeApp},
		{name: "Edge toggles to browser", preference: uiModeEdgeApp, edgePath: edge, want: uiModeBrowser},
		{name: "no Edge stays browser", preference: uiModeEdgeApp, edgePath: "", want: uiModeBrowser},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := toggledUIMode(tc.preference, tc.edgePath); got != tc.want {
				t.Errorf("toggledUIMode(%q, %q) = %q, want %q", tc.preference, tc.edgePath, got, tc.want)
			}
		})
	}
}

func TestLoadLauncherStateMigratesLegacyJSON(t *testing.T) {
	base := t.TempDir()
	t.Setenv("APPDATA", base)
	previousRecents, previousUIMode := recents, uiMode
	t.Cleanup(func() {
		recents, uiMode = previousRecents, previousUIMode
	})

	dir := filepath.Join(base, "DecisionForge")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	legacy := filepath.Join(dir, "launcher.json")
	if err := os.WriteFile(legacy, []byte(`{"recents":["C:\\one","C:\\two"]}`), 0o600); err != nil {
		t.Fatalf("write legacy recents: %v", err)
	}

	if err := loadLauncherState(); err != nil {
		t.Fatalf("loadLauncherState: %v", err)
	}
	wantRecents := []string{`C:\one`, `C:\two`}
	if !reflect.DeepEqual(recents, wantRecents) {
		t.Errorf("recents = %v, want %v", recents, wantRecents)
	}
	if uiMode != "" {
		t.Errorf("uiMode = %q, want the availability default", uiMode)
	}

	ymlPath := filepath.Join(dir, "launcher.yml")
	data, err := os.ReadFile(ymlPath)
	if err != nil {
		t.Fatalf("migrated launcher.yml missing: %v", err)
	}
	var migrated launcherState
	if err := yaml.Unmarshal(data, &migrated); err != nil {
		t.Fatalf("parse migrated launcher.yml: %v\n%s", err, data)
	}
	if !reflect.DeepEqual(migrated.Recents, wantRecents) {
		t.Errorf("migrated recents = %v, want %v", migrated.Recents, wantRecents)
	}
	if migrated.UIMode != "" {
		t.Errorf("migrated ui_mode = %q, want empty", migrated.UIMode)
	}

	// Once launcher.yml exists it wins over the legacy JSON file.
	if err := os.WriteFile(ymlPath, []byte("recents:\n  - C:\\new\nui_mode: browser\n"), 0o600); err != nil {
		t.Fatalf("rewrite launcher.yml: %v", err)
	}
	if err := os.WriteFile(legacy, []byte(`{"recents":["C:\\legacy"]}`), 0o600); err != nil {
		t.Fatalf("rewrite legacy recents: %v", err)
	}
	if err := loadLauncherState(); err != nil {
		t.Fatalf("loadLauncherState after rewrite: %v", err)
	}
	if !reflect.DeepEqual(recents, []string{`C:\new`}) {
		t.Errorf("recents = %v, want launcher.yml value", recents)
	}
	if uiMode != uiModeBrowser {
		t.Errorf("uiMode = %q, want %q", uiMode, uiModeBrowser)
	}
}

func TestLauncherStateRoundTripPreservesRecentsAndUIMode(t *testing.T) {
	base := t.TempDir()
	t.Setenv("APPDATA", base)
	previousRecents, previousUIMode := recents, uiMode
	t.Cleanup(func() {
		recents, uiMode = previousRecents, previousUIMode
	})
	recents = []string{`C:\one`}
	uiMode = ""

	saveRecents(`C:\two`)
	path := filepath.Join(base, "DecisionForge", "launcher.yml")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read launcher.yml: %v", err)
	}
	var saved launcherState
	if err := yaml.Unmarshal(data, &saved); err != nil {
		t.Fatalf("parse launcher.yml: %v\n%s", err, data)
	}
	if saved.UIMode != "" {
		t.Errorf("auto mode stored ui_mode = %q, want empty", saved.UIMode)
	}
	if !reflect.DeepEqual(saved.Recents, []string{`C:\two`, `C:\one`}) {
		t.Errorf("saved recents = %v, want [C:\\two C:\\one]", saved.Recents)
	}

	uiMode = uiModeBrowser
	saveRecents(`C:\three`)
	recents = nil
	uiMode = ""
	if err := loadLauncherState(); err != nil {
		t.Fatalf("loadLauncherState with browser mode: %v", err)
	}
	if !reflect.DeepEqual(recents, []string{`C:\three`, `C:\two`, `C:\one`}) {
		t.Errorf("recents after browser save = %v", recents)
	}
	if uiMode != uiModeBrowser {
		t.Errorf("uiMode after browser save = %q, want %q", uiMode, uiModeBrowser)
	}

	uiMode = uiModeEdgeApp
	saveRecents(`C:\four`)
	recents = nil
	uiMode = ""
	if err := loadLauncherState(); err != nil {
		t.Fatalf("loadLauncherState: %v", err)
	}
	wantRecents := []string{`C:\four`, `C:\three`, `C:\two`, `C:\one`}
	if !reflect.DeepEqual(recents, wantRecents) {
		t.Errorf("recents = %v, want %v", recents, wantRecents)
	}
	if uiMode != uiModeEdgeApp {
		t.Errorf("uiMode = %q, want %q", uiMode, uiModeEdgeApp)
	}
}

func TestLoadLauncherStateDefaultsAndCorruptFiles(t *testing.T) {
	base := t.TempDir()
	t.Setenv("APPDATA", base)
	previousRecents, previousUIMode := recents, uiMode
	t.Cleanup(func() {
		recents, uiMode = previousRecents, previousUIMode
	})

	// Missing files: defaults, no error, and no new file created.
	recents = []string{`C:\stale`}
	uiMode = uiModeEdgeApp
	if err := loadLauncherState(); err != nil {
		t.Fatalf("loadLauncherState with no files: %v", err)
	}
	if recents != nil || uiMode != "" {
		t.Errorf("missing file state = (%v, %q), want (nil, \"\")", recents, uiMode)
	}
	if _, err := os.Stat(filepath.Join(base, "DecisionForge", "launcher.yml")); !os.IsNotExist(err) {
		t.Errorf("missing state created launcher.yml: %v", err)
	}

	dir := filepath.Join(base, "DecisionForge")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	path := filepath.Join(dir, "launcher.yml")
	if err := os.WriteFile(path, []byte("recents: [unterminated\n"), 0o600); err != nil {
		t.Fatalf("write corrupt yaml: %v", err)
	}
	recents = []string{`C:\stale`}
	uiMode = uiModeEdgeApp
	if err := loadLauncherState(); err != nil {
		t.Fatalf("corrupt launcher.yml must not fail: %v", err)
	}
	if recents != nil || uiMode != "" {
		t.Errorf("corrupt file state = (%v, %q), want defaults", recents, uiMode)
	}

	if err := os.WriteFile(path, []byte("recents:\n  - C:\\project\nui_mode: unexpected\n"), 0o600); err != nil {
		t.Fatalf("write invalid ui_mode: %v", err)
	}
	if err := loadLauncherState(); err != nil {
		t.Fatalf("loadLauncherState with invalid ui_mode: %v", err)
	}
	if !reflect.DeepEqual(recents, []string{`C:\project`}) {
		t.Errorf("recents = %v, want [C:\\project]", recents)
	}
	if uiMode != "" {
		t.Errorf("invalid ui_mode = %q, want empty availability default", uiMode)
	}
}

func TestEdgeExecutableCandidatesUseStandardLocations(t *testing.T) {
	t.Setenv("ProgramFiles(x86)", `C:\Program Files (x86)`)
	t.Setenv("ProgramFiles", `C:\Program Files`)
	t.Setenv("LOCALAPPDATA", `C:\Users\test\AppData\Local`)

	got := edgeExecutableCandidates()
	want := []string{
		filepath.Join(`C:\Program Files (x86)`, "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(`C:\Program Files`, "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(`C:\Users\test\AppData\Local`, "Microsoft", "Edge", "Application", "msedge.exe"),
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("edgeExecutableCandidates() = %v, want %v", got, want)
	}

	t.Setenv("ProgramFiles(x86)", "")
	t.Setenv("ProgramFiles", "")
	t.Setenv("LOCALAPPDATA", "")
	if got := edgeExecutableCandidates(); len(got) != 0 {
		t.Errorf("edgeExecutableCandidates() with empty env = %v, want none", got)
	}
}
