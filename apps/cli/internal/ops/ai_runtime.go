package ops

import (
	"context"
	"os"

	aiopenrouter "github.com/romankreisel/decision-forge/pkg/ai/openrouter"
	"github.com/romankreisel/decision-forge/pkg/config"
	"github.com/romankreisel/decision-forge/pkg/secrets"
)

// resolveAIForProject resolves the AI runtime for a CLI command without
// constructing an HTTP handler or duplicating provider wiring.
func resolveAIForProject(ctx context.Context, projectRoot string, store secrets.Store, factory aiRuntimeFactory, client *aiopenrouter.Client, opts aiRuntimeOptions) (*aiRuntime, error) {
	cfg, err := config.Load(projectRoot)
	if err != nil {
		return nil, err
	}
	return resolveAIWithConfig(ctx, projectRoot, cfg, store, factory, client, opts)
}

// storeFromEnv resolves the same secret store the web command uses. Commands
// call it only when their options did not inject a store for tests.
func storeFromEnv() (secrets.Store, error) {
	return secretStoreFromEnv(os.Getenv)
}
