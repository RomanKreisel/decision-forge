package api

// AIModelBody describes a role-compatible model returned from the configured
// provider's public catalog. It contains pricing metadata, never credentials.
type AIModelBody struct {
	ID                      string `json:"id" doc:"Provider model ID"`
	Name                    string `json:"name" doc:"Display name"`
	Description             string `json:"description" required:"false" doc:"Provider description"`
	ContextLength           int    `json:"contextLength" doc:"Maximum model context length in tokens"`
	PromptPricePerToken     string `json:"promptPricePerToken" doc:"Listed input price per token"`
	CompletionPricePerToken string `json:"completionPricePerToken" doc:"Listed output price per token"`
	Available               bool   `json:"available" doc:"Whether the provider serves this model to DecisionForge"`
	UnavailableReason       string `json:"unavailableReason" required:"false" doc:"Machine-readable reason when available is false (for example free_tier_only)"`
}

// ListAIModelsInput filters a provider's public catalog by role and search text.
// Provider and Plan let Settings browse the catalog for a staged provider before
// the provider change is saved; empty means the saved configuration.
type ListAIModelsInput struct {
	Role     string `query:"role" enum:"embedding,chat" required:"true" doc:"Required model capability"`
	Query    string `query:"q" required:"false" doc:"Case-insensitive search over model ID, name, and description"`
	Provider string `query:"provider" required:"false" doc:"Provider to browse; empty uses the saved ai_provider"`
	Plan     string `query:"plan" required:"false" doc:"OpenCode plan to browse; empty uses the saved plan or the default"`
	BaseURL  string `query:"baseUrl" required:"false" doc:"Connection address override for a staged Ollama or OpenAI-compatible provider"`
}

// ListAIModelsOutput is a list of models with the requested capability.
type ListAIModelsOutput struct {
	Body []AIModelBody
}

// AITestBody selects which connection test to run.
type AITestBody struct {
	Mode string `json:"mode" enum:"credentials,completion" doc:"credentials checks the key without token spend; completion sends a tiny chat request"`
}

// AITestInput is the request for a connection test.
type AITestInput struct {
	Body AITestBody
}

// AITestResultBody reports one connection-test outcome. A provider failure is a
// successful 200 response with ok=false and a safe machine-readable code; the
// key, Authorization header, and raw response body are never included.
type AITestResultBody struct {
	OK        bool   `json:"ok" doc:"Whether the test succeeded"`
	Provider  string `json:"provider" doc:"Provider under test"`
	Plan      string `json:"plan" required:"false" doc:"OpenCode plan under test, when applicable"`
	Model     string `json:"model" required:"false" doc:"Model used by the completion test"`
	LatencyMS int    `json:"latencyMs" doc:"Round-trip time in milliseconds"`
	Code      string `json:"code" required:"false" doc:"Machine-readable failure code"`
	Message   string `json:"message" required:"false" doc:"Safe human-readable failure message"`
	Detail    string `json:"detail" required:"false" doc:"Sanitized diagnostics (HTTP status and redacted provider reason); never contains the key"`
}

// AITestOutput is the response for a connection test.
type AITestOutput struct {
	Body AITestResultBody
}
