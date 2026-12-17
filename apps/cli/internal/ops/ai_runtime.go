package ops

import (
	"context"
	"os"

	aiopenrouter "github.com/romankreisel/decision-forge/pkg/ai/openrouter"
	"github.com/romankreisel/decision-forge/pkg/secrets"
)

// resolveAIForProject resolves the AI runtime for a project without going
// through an HTTP request. The APIHandler is only a carrier for the project
// root, secret store, provider factory, and OpenRouter client here; resolveAI
// performs no HTTP work. Keeping one entry point stops the CLI from growing a
// second provider/keychain implementation.
func resolveAIForProject(ctx context.Context, projectRoot string, store secrets.Store, factory aiRuntimeFactory, client *aiopenrouter.Client, opts aiRuntimeOptions) (*aiRuntime, error) {
	h := &APIHandler{projectRoot: projectRoot, secrets: store, aiFactory: factory, aiClient: client}
	return h.resolveAI(ctx, opts)
}

// storeFromEnv resolves the same secret store the web command uses. Commands
// call it only when their options did not inject a store for tests.
func storeFromEnv() (secrets.Store, error) {
	return secretStoreFromEnv(os.Getenv)
}
