package ops

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"strings"
	"time"

	"github.com/romankreisel/decision-forge/pkg/adrsummary"
	"github.com/romankreisel/decision-forge/pkg/config"
	"github.com/romankreisel/decision-forge/pkg/rag"
	"github.com/romankreisel/decision-forge/pkg/secrets"
)

// AIStatusOptions configures `dfcli ai status`.
type AIStatusOptions struct {
	Format string
	// Store overrides the keychain lookup; tests inject a memory store.
	Store secrets.Store
	// CheckCredentials runs the saved-value catalog check.
	CheckCredentials bool
	// TestCompletion sends a tiny non-streaming completion.
	TestCompletion bool
	runtimeFactory aiRuntimeFactory
}

type aiConnectionTestReport struct {
	Ran       bool   `json:"ran"`
	OK        bool   `json:"ok"`
	Provider  string `json:"provider,omitempty"`
	Plan      string `json:"plan,omitempty"`
	Model     string `json:"model,omitempty"`
	LatencyMS int    `json:"latencyMs"`
	Code      string `json:"code,omitempty"`
	Message   string `json:"message,omitempty"`
	Detail    string `json:"detail,omitempty"`
}

type aiConnectionTestsReport struct {
	Credentials *aiConnectionTestReport `json:"credentials,omitempty"`
	Completion  *aiConnectionTestReport `json:"completion,omitempty"`
}

type sidecarStatusReport struct {
	Configured bool    `json:"configured"`
	UpToDate   int     `json:"upToDate"`
	Total      int     `json:"total"`
	Percent    float64 `json:"percent"`
}

// aiStatusReport is the stable JSON shape of `dfcli ai status`.
type aiStatusReport struct {
	Ready             bool                     `json:"ready"`
	AIEnabled         bool                     `json:"aiEnabled"`
	Provider          string                   `json:"provider"`
	Plan              string                   `json:"plan"`
	KeyScope          string                   `json:"keyScope"`
	KeyConfigured     bool                     `json:"keyConfigured"`
	ChatModel         string                   `json:"chatModel"`
	SummaryModel      string                   `json:"summaryModel"`
	SearchModel       string                   `json:"searchModel"`
	EmbeddingModel    string                   `json:"embeddingModel"`
	SummarySidecars   sidecarStatusReport      `json:"summarySidecars"`
	EmbeddingSidecars sidecarStatusReport      `json:"embeddingSidecars"`
	Sidecars          sidecarStatusReport      `json:"sidecars"`
	ConnectionTests   *aiConnectionTestsReport `json:"connectionTests,omitempty"`
}

// RunAIStatus prints the AI configuration state. Without connection-test
// flags it performs no network calls; with --check-credentials or
// --test-completion it runs the same saved-value tests as the SPA. It never
// prints the key. An unconfigured project is valid without test flags (exit 0).
func RunAIStatus(env Env, opts AIStatusOptions) error {
	project, err := env.Project()
	if err != nil {
		return err
	}
	format := strings.ToLower(strings.TrimSpace(opts.Format))
	if format == "" {
		format = "text"
	}
	if format != "text" && format != "json" {
		return fmt.Errorf("unsupported format %q (valid: text, json)", opts.Format)
	}
	cfg := project.Config
	providerName := strings.TrimSpace(cfg.AIProvider)
	keyScope := strings.TrimSpace(cfg.AIKeyScope)
	if keyScope == "" {
		keyScope = config.AIKeyScopeGlobal
	}
	store := opts.Store
	if store == nil {
		if resolved, storeErr := secretStoreFromEnv(os.Getenv); storeErr == nil {
			store = resolved
		}
	}
	keyConfigured := false
	if providerName != "" {
		if providerKeyConfiguredFromEnv(providerName) {
			keyConfigured = true
		}
	}
	if providerName != "" && !keyConfigured {
		account := secrets.GlobalAIKeyAccount(providerName)
		if keyScope == config.AIKeyScopeProject {
			account = ""
			if strings.TrimSpace(cfg.ProjectID) != "" {
				account = secrets.ProjectAIKeyAccount(cfg.ProjectID, providerName)
			}
		}
		if store != nil && account != "" {
			if configured, isSetErr := store.IsSet(account); isSetErr == nil {
				keyConfigured = configured
			}
		}
	}
	report := aiStatusReport{
		AIEnabled:      cfg.AIEnabled,
		Provider:       providerName,
		Plan:           cfg.AIOpenCodePlan,
		KeyScope:       keyScope,
		KeyConfigured:  keyConfigured,
		ChatModel:      cfg.EffectiveAIChatModel(),
		SummaryModel:   cfg.EffectiveAISummaryModel(),
		SearchModel:    cfg.EffectiveAISearchModel(),
		EmbeddingModel: cfg.EffectiveAIEmbeddingModel(),
	}
	report.SummarySidecars = summarySidecarStatus(project.AdrDir, report.SummaryModel)
	report.EmbeddingSidecars = embeddingSidecarStatus(project.AdrDir, report.EmbeddingModel)
	report.Sidecars = combineSidecarStatus(report.SummarySidecars, report.EmbeddingSidecars)
	if opts.CheckCredentials || opts.TestCompletion {
		report.ConnectionTests = runAIStatusConnectionTests(project, store, opts)
	}
	report.Ready = report.AIEnabled && providerName != "" &&
		(config.ProviderKeyless(providerName) || keyConfigured) &&
		report.ChatModel != "" && report.EmbeddingModel != ""

	if format == "json" {
		data, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			return err
		}
		if _, err = fmt.Fprintln(env.Stdout, string(data)); err != nil {
			return err
		}
		if connectionTestsFailed(report.ConnectionTests) {
			return errors.New("one or more AI connection tests failed")
		}
		return nil
	}

	providerLabel := "not configured"
	if providerName != "" {
		providerLabel = providerName
		if config.ProviderDefaultPlan(providerName) != "" {
			plan := report.Plan
			if plan == "" {
				plan = config.ProviderDefaultPlan(providerName)
			}
			providerLabel += " (" + config.ProviderPlanLabel(providerName, plan) + ")"
		}
	}
	fmt.Fprintf(env.Stdout, "AI enabled: %s\n", yesNo(report.AIEnabled))
	fmt.Fprintf(env.Stdout, "Provider: %s\n", providerLabel)
	fmt.Fprintf(env.Stdout, "Key scope: %s\n", keyScope)
	fmt.Fprintf(env.Stdout, "Key configured: %s\n", yesNo(keyConfigured))
	fmt.Fprintf(env.Stdout, "Chat model: %s\n", displayModel(report.ChatModel))
	fmt.Fprintf(env.Stdout, "Summary model: %s\n", displayModel(report.SummaryModel))
	fmt.Fprintf(env.Stdout, "Search model: %s\n", displayModel(report.SearchModel))
	fmt.Fprintf(env.Stdout, "Embedding model: %s\n", displayModel(report.EmbeddingModel))
	fmt.Fprintf(env.Stdout, "Summary sidecars: %s\n", sidecarStatusText(report.SummarySidecars))
	fmt.Fprintf(env.Stdout, "Embedding sidecars: %s\n", sidecarStatusText(report.EmbeddingSidecars))
	fmt.Fprintf(env.Stdout, "Sidecars: %s\n", sidecarStatusText(report.Sidecars))
	fmt.Fprintf(env.Stdout, "Ready: %s\n", yesNo(report.Ready))
	printConnectionTests(env, report.ConnectionTests)
	if connectionTestsFailed(report.ConnectionTests) {
		return errors.New("one or more AI connection tests failed")
	}
	return nil
}

const connectionTestTimeout = 30 * time.Second

func runAIStatusConnectionTests(project *Project, store secrets.Store, opts AIStatusOptions) *aiConnectionTestsReport {
	report := &aiConnectionTestsReport{}
	ctx, cancel := context.WithTimeout(context.Background(), connectionTestTimeout)
	defer cancel()
	rt, err := resolveAIForProject(ctx, project.Root, store, opts.runtimeFactory, nil, aiRuntimeOptions{RequireEnabled: true, RequireKey: true})
	if err != nil {
		message := aiUnavailableMessage(err)
		if opts.CheckCredentials {
			report.Credentials = unavailableConnectionTest("unavailable", message)
		}
		if opts.TestCompletion {
			report.Completion = unavailableConnectionTest("unavailable", message)
		}
		return report
	}
	model := rt.Config.EffectiveAIChatModel()
	if opts.CheckCredentials {
		report.Credentials = runConnectionTest(ctx, "credentials", rt, model)
	}
	if opts.TestCompletion {
		if strings.TrimSpace(model) == "" {
			report.Completion = unavailableConnectionTest("model_missing", "choose a chat model in Settings")
		} else {
			report.Completion = runConnectionTest(ctx, "completion", rt, model)
		}
	}
	return report
}

func unavailableConnectionTest(code, message string) *aiConnectionTestReport {
	return &aiConnectionTestReport{Ran: true, OK: false, Code: code, Message: message}
}

func runConnectionTest(ctx context.Context, mode string, rt *aiRuntime, model string) *aiConnectionTestReport {
	result := &aiConnectionTestReport{Ran: true, Provider: rt.ProviderName, Plan: rt.Plan, Model: model}
	started := time.Now()
	var detail string
	var testErr error
	if mode == "credentials" {
		if rt.CheckCredentials == nil {
			testErr = errors.New("credential check is unavailable")
		} else {
			testErr = rt.CheckCredentials(ctx)
		}
	} else {
		if rt.TestCompletion == nil {
			testErr = errors.New("completion test is unavailable")
		} else {
			detail, testErr = rt.TestCompletion(ctx, model)
		}
	}
	result.LatencyMS = int(time.Since(started).Milliseconds())
	if testErr == nil {
		result.OK = true
		result.Detail = sanitizeTestDetail(detail, rt.Key)
		if result.Detail == "" {
			result.Detail = "The provider accepted the saved credentials and request."
		}
		return result
	}
	result.Code, result.Message, result.Detail = classifyAITestError(mode, testErr, rt.Key)
	return result
}

func printConnectionTests(env Env, tests *aiConnectionTestsReport) {
	if tests == nil {
		return
	}
	if tests.Credentials != nil {
		printConnectionTest(env, "Credentials check", tests.Credentials)
	}
	if tests.Completion != nil {
		printConnectionTest(env, "Chat completion check", tests.Completion)
	}
}

func printConnectionTest(env Env, label string, test *aiConnectionTestReport) {
	if test.OK {
		fmt.Fprintf(env.Stdout, "%s: OK (%d ms)\n", label, test.LatencyMS)
		if strings.TrimSpace(test.Detail) != "" {
			fmt.Fprintf(env.Stdout, "  %s\n", test.Detail)
		}
		return
	}
	message := strings.TrimSpace(test.Message)
	if message == "" {
		message = "failed"
	}
	fmt.Fprintf(env.Stdout, "%s: FAILED (%s)\n", label, message)
	if strings.TrimSpace(test.Detail) != "" {
		fmt.Fprintf(env.Stdout, "  %s\n", test.Detail)
	}
}

func connectionTestsFailed(tests *aiConnectionTestsReport) bool {
	if tests == nil {
		return false
	}
	return (tests.Credentials != nil && !tests.Credentials.OK) ||
		(tests.Completion != nil && !tests.Completion.OK)
}

func summarySidecarStatus(adrDir, model string) sidecarStatusReport {
	status, err := adrsummary.NewService(adrDir, model, nil).SidecarStatus()
	if err != nil {
		return sidecarStatusReport{Configured: strings.TrimSpace(model) != ""}
	}
	return sidecarStatusReport{
		Configured: status.Configured,
		UpToDate:   status.UpToDate,
		Total:      status.Total,
		Percent:    sidecarPercent(status.UpToDate, status.Total),
	}
}

func embeddingSidecarStatus(adrDir, model string) sidecarStatusReport {
	status, err := rag.NewService(adrDir, model, nil).SidecarStatus()
	if err != nil {
		return sidecarStatusReport{Configured: strings.TrimSpace(model) != ""}
	}
	return sidecarStatusReport{
		Configured: status.Configured,
		UpToDate:   status.UpToDate,
		Total:      status.Total,
		Percent:    sidecarPercent(status.UpToDate, status.Total),
	}
}

func combineSidecarStatus(first, second sidecarStatusReport) sidecarStatusReport {
	total := first.Total + second.Total
	upToDate := first.UpToDate + second.UpToDate
	return sidecarStatusReport{
		Configured: first.Configured || second.Configured,
		UpToDate:   upToDate,
		Total:      total,
		Percent:    sidecarPercent(upToDate, total),
	}
}

func sidecarPercent(upToDate, total int) float64 {
	if total == 0 {
		return 0
	}
	return math.Round(float64(upToDate)*1000/float64(total)) / 10
}

func sidecarStatusText(status sidecarStatusReport) string {
	text := fmt.Sprintf("%d/%d up to date (%.1f%%)", status.UpToDate, status.Total, status.Percent)
	if status.Total > 0 && !status.Configured {
		text += " (model not configured)"
	}
	return text
}

func yesNo(value bool) string {
	if value {
		return "yes"
	}
	return "no"
}

func displayModel(model string) string {
	if strings.TrimSpace(model) == "" {
		return "not configured"
	}
	return model
}
