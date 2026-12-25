package ops

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/romankreisel/decision-forge/pkg/adrstore"
	"github.com/romankreisel/decision-forge/pkg/config"
	"github.com/romankreisel/decision-forge/pkg/secrets"
)

func aiStatusEnv(t *testing.T, root string) (Env, *bytes.Buffer) {
	t.Helper()
	out := &bytes.Buffer{}
	cfg, err := config.Load(root)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	return Env{
		Stdout: out,
		Stderr: &bytes.Buffer{},
		Project: func() (*Project, error) {
			return &Project{Root: root, AdrDir: cfg.AdrDirAbs(root), Config: cfg, Repo: adrstore.NewFSAdrRepository(cfg.AdrDirAbs(root))}, nil
		},
	}, out
}

func writeAIStatusConfig(t *testing.T, contents string) string {
	t.Helper()
	root := t.TempDir()
	writeProjectConfig(t, root, contents)
	return root
}

func TestAIStatusUnconfiguredExitsCleanly(t *testing.T) {
	root := writeAIStatusConfig(t, "version: 1\nadr_dir: docs/adr\n")
	env, out := aiStatusEnv(t, root)

	if err := RunAIStatus(env, AIStatusOptions{}); err != nil {
		t.Fatalf("RunAIStatus: %v", err)
	}
	text := out.String()
	for _, want := range []string{"Provider: not configured", "Key configured: no", "Ready: no", "Chat model: not configured"} {
		if !strings.Contains(text, want) {
			t.Errorf("output = %q, want %q", text, want)
		}
	}
}

func TestAIStatusReportsFakeProviderAndEffectiveModels(t *testing.T) {
	root := writeAIStatusConfig(t, "version: 1\nadr_dir: docs/adr\nai_enabled: true\nai_provider: fake\n")
	store := secrets.NewMemoryStore()
	if err := store.Set("fake", "memory-key"); err != nil {
		t.Fatalf("set key: %v", err)
	}
	env, out := aiStatusEnv(t, root)
	env.Stdout = out

	if err := RunAIStatus(env, AIStatusOptions{Store: store}); err != nil {
		t.Fatalf("RunAIStatus: %v", err)
	}
	text := out.String()
	for _, want := range []string{"Provider: fake", "Key configured: yes", "Chat model: openai/gpt-6-luna", "Embedding model: openai/text-embedding-3-small", "Ready: yes"} {
		if !strings.Contains(text, want) {
			t.Errorf("output = %q, want %q", text, want)
		}
	}
}

func TestAIStatusJSONIsStableAndOmitsKeyMaterial(t *testing.T) {
	root := writeAIStatusConfig(t, "version: 1\nadr_dir: docs/adr\nai_enabled: true\nai_provider: opencode\nai_opencode_plan: payg\n")
	store := secrets.NewMemoryStore()
	const sentinel = "sentinel-status-key"
	if err := store.Set("opencode", sentinel); err != nil {
		t.Fatalf("set key: %v", err)
	}
	env, out := aiStatusEnv(t, root)

	if err := RunAIStatus(env, AIStatusOptions{Format: "json", Store: store}); err != nil {
		t.Fatalf("RunAIStatus: %v", err)
	}
	var report map[string]any
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatalf("decode JSON: %v", err)
	}
	for _, field := range []string{"ready", "aiEnabled", "provider", "plan", "keyScope", "keyConfigured", "chatModel", "summaryModel", "searchModel", "embeddingModel", "summarySidecars", "embeddingSidecars", "sidecars"} {
		if _, ok := report[field]; !ok {
			t.Errorf("JSON missing field %q: %v", field, report)
		}
	}
	if report["provider"] != "opencode" || report["plan"] != "payg" || report["keyConfigured"] != true || report["ready"] != true {
		t.Errorf("report = %v", report)
	}
	if report["chatModel"] != "gpt-6-luna" || report["embeddingModel"] != "text-embedding-3-small" {
		t.Errorf("effective models = %v", report)
	}
	if strings.Contains(out.String(), sentinel) {
		t.Error("status output leaked the key")
	}
}

func TestAIStatusRunsConnectionTests(t *testing.T) {
	t.Setenv(fakeScriptsEnv, "../../../../testdata/fake-provider-scripts")
	root := writeAIStatusConfig(t, "version: 1\nadr_dir: docs/adr\nai_enabled: true\nai_provider: fake\n")
	env, out := aiStatusEnv(t, root)

	if err := RunAIStatus(env, AIStatusOptions{
		Store: secrets.NewMemoryStore(), CheckCredentials: true, TestCompletion: true,
	}); err != nil {
		t.Fatalf("RunAIStatus: %v", err)
	}
	text := out.String()
	for _, want := range []string{"Credentials check: OK", "Chat completion check: OK", "The provider accepted the saved credentials and request."} {
		if !strings.Contains(text, want) {
			t.Errorf("output = %q, want %q", text, want)
		}
	}

	out.Reset()
	if err := RunAIStatus(env, AIStatusOptions{
		Format: "json", Store: secrets.NewMemoryStore(), CheckCredentials: true, TestCompletion: true,
	}); err != nil {
		t.Fatalf("RunAIStatus json: %v", err)
	}
	var report struct {
		ConnectionTests struct {
			Credentials struct {
				Ran bool `json:"ran"`
				OK  bool `json:"ok"`
			} `json:"credentials"`
			Completion struct {
				Ran   bool   `json:"ran"`
				OK    bool   `json:"ok"`
				Model string `json:"model"`
			} `json:"completion"`
		} `json:"connectionTests"`
	}
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatalf("decode JSON: %v", err)
	}
	if !report.ConnectionTests.Credentials.Ran || !report.ConnectionTests.Credentials.OK {
		t.Fatalf("credentials = %+v", report.ConnectionTests.Credentials)
	}
	if !report.ConnectionTests.Completion.Ran || !report.ConnectionTests.Completion.OK || report.ConnectionTests.Completion.Model == "" {
		t.Fatalf("completion = %+v", report.ConnectionTests.Completion)
	}
}

func TestAIStatusConnectionTestFailureExitsNonZero(t *testing.T) {
	root := writeAIStatusConfig(t, "version: 1\nadr_dir: docs/adr\nai_enabled: true\nai_provider: fake\n")
	env, out := aiStatusEnv(t, root)
	factory := func(context.Context, aiRuntimeFactoryConfig) (*aiRuntime, error) {
		return &aiRuntime{
			ProviderName: "fake",
			CheckCredentials: func(context.Context) error {
				return errors.New("provider rejected the credential")
			},
		}, nil
	}
	err := RunAIStatus(env, AIStatusOptions{
		Store: secrets.NewMemoryStore(), CheckCredentials: true, runtimeFactory: factory,
	})
	if err == nil {
		t.Fatal("RunAIStatus did not report the failed credential check")
	}
	if !strings.Contains(out.String(), "Credentials check: FAILED") {
		t.Fatalf("output = %q", out.String())
	}
}

func TestAIStatusRejectsUnsupportedFormat(t *testing.T) {
	root := writeAIStatusConfig(t, "version: 1\nadr_dir: docs/adr\n")
	env, _ := aiStatusEnv(t, root)
	if err := RunAIStatus(env, AIStatusOptions{Format: "yaml"}); err == nil {
		t.Fatal("RunAIStatus accepted an unsupported format")
	}
}

func TestAIStatusReportsEnvironmentKey(t *testing.T) {
	t.Setenv("OPENROUTER_API_KEY", "env-status-key")
	t.Setenv("OPENCODE_API_KEY", "")
	root := writeAIStatusConfig(t, "version: 1\nadr_dir: docs/adr\nai_enabled: true\nai_provider: openrouter\n")
	env, out := aiStatusEnv(t, root)

	if err := RunAIStatus(env, AIStatusOptions{Store: secrets.NewMemoryStore()}); err != nil {
		t.Fatalf("RunAIStatus: %v", err)
	}
	text := out.String()
	for _, want := range []string{"Key configured: yes", "Ready: yes"} {
		if !strings.Contains(text, want) {
			t.Errorf("output = %q, want %q", text, want)
		}
	}
	if strings.Contains(text, "env-status-key") {
		t.Error("status output leaked the environment key")
	}
}

func TestAIStatusReportsProjectScopeAndUsesProjectAccount(t *testing.T) {
	root := t.TempDir()
	writeProjectConfig(t, root, "version: 1\nadr_dir: docs/adr\n")
	writeProjectAISettings(t, root, "version: 1\nai_enabled: true\nai_provider: openrouter\nai_key_scope: project\n")
	projectID, err := config.EnsureProjectID(root)
	if err != nil {
		t.Fatalf("EnsureProjectID: %v", err)
	}
	store := secrets.NewMemoryStore()
	if err := store.Set(secrets.ProjectAIKeyAccount(projectID, "openrouter"), "project-key"); err != nil {
		t.Fatalf("set project key: %v", err)
	}
	env, out := aiStatusEnv(t, root)

	if err := RunAIStatus(env, AIStatusOptions{Store: store}); err != nil {
		t.Fatalf("RunAIStatus: %v", err)
	}
	text := out.String()
	for _, want := range []string{"Key scope: project", "Key configured: yes", "Ready: yes"} {
		if !strings.Contains(text, want) {
			t.Errorf("output = %q, want %q", text, want)
		}
	}
}
