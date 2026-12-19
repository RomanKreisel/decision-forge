// Package fake provides a deterministic, offline AI provider used by tests
// and demo mode. It replays trigger-keyed scripts instead of contacting a
// remote model, and pairs with a deterministic hash-based embedder so
// retrieval-based tools also work offline.
package fake

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/romankreisel/decision-forge/pkg/ai/provider"
)

// Step is one scripted step of a fake run.
type Step struct {
	// Text streams as message deltas when non-empty.
	Text string `json:"text,omitempty"`
	// Tool emits a complete tool call with the given name and arguments.
	Tool string          `json:"tool,omitempty"`
	Args json.RawMessage `json:"args,omitempty"`
}

// ScriptError ends the run with a provider error.
type ScriptError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Script is one trigger-keyed fixture script.
type Script struct {
	// Trigger is a case-insensitive substring of the user's message that
	// selects this script. Empty matches only the fallback script.
	Trigger string `json:"trigger,omitempty"`
	Steps   []Step `json:"steps,omitempty"`
	// FinalText ends the run with this assistant text.
	FinalText string `json:"finalText,omitempty"`
	// Text overrides FinalText for a non-JSON CompleteChat call (for example
	// the semantic-search answer stage).
	Text string `json:"text,omitempty"`
	// JSONText overrides FinalText for a JSON-response CompleteChat call (for
	// example the semantic-search rerank stage).
	JSONText string       `json:"jsonText,omitempty"`
	Error    *ScriptError `json:"error,omitempty"`
	// EmbedError makes Embeddings fail when the joined embedding input
	// contains Trigger. EmbedFailures limits how many matching embedding calls
	// fail; zero fails every matching call. CompleteChat ignores EmbedError.
	EmbedError    *ScriptError `json:"embedError,omitempty"`
	EmbedFailures int          `json:"embedFailures,omitempty"`
	// Usage models provider token accounting so cost accounting is exercised.
	Usage *provider.Usage `json:"usage,omitempty"`
	// StepDelayMS sleeps between steps so tests can observe streaming states
	// and the single-run guard.
	StepDelayMS int `json:"stepDelayMs,omitempty"`
	// DeltaSize is the streamed chunk length; 0 uses the default.
	DeltaSize int `json:"deltaSize,omitempty"`
	// embedFailures counts embedding calls that already consumed the script's
	// failure budget.
	embedFailures atomic.Int64
}

// Provider replays scripts. It implements provider.Provider. The embedding
// method makes it usable as a rag.Embedder for offline retrieval.
type Provider struct {
	scripts     []*Script
	fallback    *Script
	deltaSize   int
	defaultUser provider.Usage
}

// defaultDeltaSize is the streamed chunk length when a script omits one.
const defaultDeltaSize = 24

// New loads scripts from the given JSON fixture directory. Files are read
// sorted by name; the first script whose trigger matches the user message
// wins. The special filename "fallback.json" (or a script with an empty
// trigger) becomes the fallback for unmatched messages.
func New(scriptDir string) (*Provider, error) {
	entries, err := os.ReadDir(scriptDir)
	if err != nil {
		return nil, fmt.Errorf("read fake provider scripts: %w", err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".json") {
			continue
		}
		names = append(names, entry.Name())
	}
	sort.Strings(names)
	p := &Provider{deltaSize: defaultDeltaSize, defaultUser: provider.Usage{PromptTokens: 100, CompletionTokens: 40, TotalTokens: 140}}
	for _, name := range names {
		data, err := os.ReadFile(filepath.Join(scriptDir, name))
		if err != nil {
			return nil, fmt.Errorf("read fake script %s: %w", name, err)
		}
		var script Script
		if err := json.Unmarshal(data, &script); err != nil {
			return nil, fmt.Errorf("parse fake script %s: %w", name, err)
		}
		if strings.EqualFold(name, "fallback.json") || script.Trigger == "" {
			p.fallback = &script
			continue
		}
		p.scripts = append(p.scripts, &script)
	}
	if p.fallback == nil {
		p.fallback = &Script{FinalText: "I did not understand that request."}
	}
	return p, nil
}

// MustNew is used in tests where fixtures are known-good.
func MustNew(scriptDir string) *Provider {
	p, err := New(scriptDir)
	if err != nil {
		panic(err)
	}
	return p
}

// ContextLength gives the fake provider a deterministic model window so the
// context-budget and usage paths work offline.
func (p *Provider) ContextLength(context.Context, string) (int, bool) {
	return 128_000, true
}

// PricePerToken marks the offline fake model as explicitly zero-priced so a
// configured cost cap can be enforced without a catalog lookup.
func (p *Provider) PricePerToken(string) (float64, float64, bool) {
	return 0, 0, true
}

// match selects the script for a user message.
func (p *Provider) match(userMessage string) *Script {
	for _, script := range p.scripts {
		if script.Trigger != "" && strings.Contains(strings.ToLower(userMessage), strings.ToLower(script.Trigger)) {
			return script
		}
	}
	return p.fallback
}

// fakeStream replays one script as normalized stream events. The context is
// the run's request context: a cancelled request ends the stream promptly so
// the caller stops the run instead of replaying the remaining delays.
type fakeStream struct {
	steps    []streamAction
	index    int
	delay    time.Duration
	closed   bool
	provider *Provider
	ctx      context.Context
}

// streamAction is one normalized event to emit.
type streamAction struct {
	event provider.StreamEvent
}

// StreamChat matches the last user message against the scripts and returns a
// replay stream. Tool calls in scripts are emitted as complete tool-call
// events; the agent loop executes them with the real tools. The replay is
// round-aware: one scripted tool call per provider round (the stream ends
// with the FinishToolCall reason the loop requires to execute calls), and
// tool results already present after the last user message mark the calls
// executed in earlier rounds, which are skipped together with the text that
// streamed alongside them. Usage is reported only on the terminal round
// because the loop accumulates usage across rounds.
func (p *Provider) StreamChat(ctx context.Context, request provider.ChatRequest) (provider.Stream, error) {
	userMessage := ""
	done := 0
	lastUser := -1
	for i := len(request.Messages) - 1; i >= 0; i-- {
		if request.Messages[i].Role == provider.RoleUser {
			userMessage = request.Messages[i].Content
			lastUser = i
			break
		}
	}
	for i := lastUser + 1; i < len(request.Messages); i++ {
		if request.Messages[i].Role == provider.RoleTool {
			done++
		}
	}
	script := p.match(userMessage)
	deltaSize := script.DeltaSize
	if deltaSize <= 0 {
		deltaSize = p.deltaSize
	}
	var actions []streamAction
	appendText := func(text string) {
		for len(text) > 0 {
			size := deltaSize
			if size > len(text) {
				size = len(text)
			}
			// Do not split UTF-8 sequences across chunks.
			for size > 1 && !validCut(text[:size]) {
				size--
			}
			if !validCut(text[:size]) {
				// A single rune can be longer than the chunk (a narrow
				// deltaSize): extend to the rune's end instead of emitting
				// an invalid fragment that renders as replacement characters.
				_, runeSize := utf8.DecodeRuneInString(text)
				if runeSize > len(text) {
					runeSize = len(text)
				}
				size = runeSize
			}
			actions = append(actions, streamAction{event: provider.StreamEvent{Kind: provider.EventTextDelta, TextDelta: text[:size]}})
			text = text[size:]
		}
	}
	// round counts the scripted rounds; steps stream into the round their
	// text/tool belongs to, and each tool step closes its round.
	round := 1
	for _, step := range script.Steps {
		if step.Text != "" && round == done+1 {
			appendText(step.Text)
		}
		if step.Tool != "" {
			if round == done+1 {
				// This round's call: emit it and end the round with the
				// finish reason that makes the loop execute the tools.
				actions = append(actions, streamAction{event: provider.StreamEvent{
					Kind: provider.EventToolCall,
					ToolCall: provider.ToolCallDelta{
						Index:          0,
						ID:             fmt.Sprintf("fake-call-%d", round),
						Name:           step.Tool,
						ArgumentsDelta: string(step.Args),
					},
				}})
				actions = append(actions, streamAction{event: provider.StreamEvent{Kind: provider.EventFinish, FinishReason: provider.FinishToolCall}})
				return &fakeStream{steps: actions, delay: time.Duration(script.StepDelayMS) * time.Millisecond, ctx: ctx}, nil
			}
			round++ // already executed in an earlier round; resume after it
		}
	}
	if script.Error != nil {
		actions = append(actions, streamAction{event: provider.StreamEvent{
			Kind: provider.EventFinish, FinishReason: "error:" + script.Error.Code + ":" + script.Error.Message,
		}})
	} else {
		appendText(script.FinalText)
	}
	usage := p.defaultUser
	if script.Usage != nil {
		usage = *script.Usage
	}
	actions = append(actions, streamAction{event: provider.StreamEvent{Kind: provider.EventFinish, FinishReason: provider.FinishStop}})
	actions = append(actions, streamAction{event: provider.StreamEvent{Kind: provider.EventUsage, Usage: usage}})
	return &fakeStream{steps: actions, delay: time.Duration(script.StepDelayMS) * time.Millisecond, ctx: ctx}, nil
}

// CompleteChat returns a deterministic summary text so compaction works
// offline. A script trigger of "compact:" on the joined system content
// selects a scripted response.
func (p *Provider) CompleteChat(ctx context.Context, model string, messages []provider.Message, jsonResponseFormat bool) (string, provider.Usage, error) {
	if err := ctx.Err(); err != nil {
		return "", provider.Usage{}, err
	}
	if !provider.AllowCompletionCall(ctx) {
		return "", provider.Usage{}, errors.New("completion call budget exceeded")
	}
	if text, ok := summarizeADRs(messages); ok {
		return text, p.defaultUser, nil
	}
	if text, ok := previewADR(messages); ok {
		return text, p.defaultUser, nil
	}
	joined := make([]string, 0, len(messages))
	for _, message := range messages {
		joined = append(joined, message.Content)
	}
	script := p.match(strings.Join(joined, " "))
	if script.Error != nil {
		return "", provider.Usage{}, fmt.Errorf("fake provider error %s: %s", script.Error.Code, script.Error.Message)
	}
	text := script.FinalText
	if jsonResponseFormat && script.JSONText != "" {
		text = script.JSONText
	}
	if !jsonResponseFormat && script.Text != "" {
		text = script.Text
	}
	if text == "" {
		text = "Summary of the earlier conversation, produced offline by the fake provider."
	}
	return text, p.defaultUser, nil
}

// previewADR recognizes the single-ADR preview task by its system marker and
// returns a deterministic two-sentence preview.
func previewADR(messages []provider.Message) (string, bool) {
	for _, message := range messages {
		if message.Role == provider.RoleSystem && strings.Contains(message.Content, "decision-forge:adr-preview") {
			return "This ADR records the team decision and its main rationale. It keeps the trade-offs visible for future changes.", true
		}
	}
	return "", false
}

// summarizeADRs recognizes the ADR-summary task by its system marker and
// returns deterministic JSON summaries, so list_adrs enrichment works offline.
func summarizeADRs(messages []provider.Message) (string, bool) {
	marked := false
	for _, message := range messages {
		if message.Role == provider.RoleSystem && strings.Contains(message.Content, "decision-forge:adr-summary") {
			marked = true
			break
		}
	}
	if !marked {
		return "", false
	}
	var inputs []struct {
		ID    string `json:"id"`
		Title string `json:"title"`
	}
	for index := len(messages) - 1; index >= 0; index-- {
		if messages[index].Role == provider.RoleUser {
			_ = json.Unmarshal([]byte(messages[index].Content), &inputs)
			break
		}
	}
	type generated struct {
		ID      string   `json:"id"`
		Summary string   `json:"summary"`
		Labels  []string `json:"labels"`
	}
	response := struct {
		Summaries []generated `json:"summaries"`
	}{Summaries: make([]generated, 0, len(inputs))}
	for _, input := range inputs {
		response.Summaries = append(response.Summaries, generated{
			ID:      input.ID,
			Summary: "Offline summary: " + input.Title + ".",
			Labels:  fakeLabels(input.Title),
		})
	}
	encoded, err := json.Marshal(response)
	if err != nil {
		return `{"summaries":[]}`, true
	}
	return string(encoded), true
}

func fakeLabels(title string) []string {
	labels := []string{"offline"}
	seen := map[string]bool{"offline": true}
	for _, word := range strings.FieldsFunc(strings.ToLower(title), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r > 0x7F)
	}) {
		if len(word) < 2 || seen[word] {
			continue
		}
		seen[word] = true
		labels = append(labels, word)
		if len(labels) == 4 {
			break
		}
	}
	if len(labels) == 1 {
		labels = append(labels, "adr")
	}
	return labels
}

// validCut reports whether the byte slice ends at a UTF-8 boundary.
func validCut(s string) bool {
	if s == "" {
		return false
	}
	// An incomplete trailing rune decodes as RuneError with size 1. A
	// legitimately encoded U+FFFD is three bytes, so size > 1 stays valid.
	r, size := utf8.DecodeLastRuneInString(s)
	return r != utf8.RuneError || size > 1
}

// Next returns the next scripted event or provider.ErrStreamEnd.
func (s *fakeStream) Next() (provider.StreamEvent, error) {
	if s.closed || s.index >= len(s.steps) {
		return provider.StreamEvent{}, provider.ErrStreamEnd
	}
	action := s.steps[s.index]
	s.index++
	if s.delay > 0 {
		// The sleep is part of the replay so tests can observe in-flight
		// states; it honours the run context so a cancelled request stops
		// the replay immediately instead of delaying the run's teardown.
		timer := time.NewTimer(s.delay)
		select {
		case <-timer.C:
		case <-s.ctx.Done():
			timer.Stop()
			s.closed = true
			return provider.StreamEvent{}, s.ctx.Err()
		}
	}
	if action.event.Kind == provider.EventFinish && strings.HasPrefix(action.event.FinishReason, "error:") {
		rest := strings.TrimPrefix(action.event.FinishReason, "error:")
		code, message, _ := strings.Cut(rest, ":")
		s.closed = true
		return provider.StreamEvent{}, &provider.StreamError{Message: fmt.Sprintf("%s: %s", code, message)}
	}
	return action.event, nil
}

// Close marks the stream closed.
func (s *fakeStream) Close() error {
	s.closed = true
	return nil
}

// embedderDim is the deterministic embedding dimension.
const embedderDim = 64

// Embeddings returns deterministic bag-of-words vectors so retrieval-based
// tools work offline. Words that appear in the query and a document raise the
// cosine similarity, which is all the E2E suite relies on. A script with an
// EmbedError and a trigger contained in the joined input simulates an
// embedding outage, optionally for the first EmbedFailures calls only.
func (p *Provider) Embeddings(_ context.Context, _ string, inputs []string) ([][]float64, error) {
	joined := strings.ToLower(strings.Join(inputs, " "))
	for _, script := range p.scripts {
		if script.EmbedError == nil || script.Trigger == "" {
			continue
		}
		if !strings.Contains(joined, strings.ToLower(script.Trigger)) {
			continue
		}
		if script.EmbedFailures > 0 && script.embedFailures.Add(1) > int64(script.EmbedFailures) {
			continue
		}
		return nil, fmt.Errorf("fake provider error %s: %s", script.EmbedError.Code, script.EmbedError.Message)
	}
	vectors := make([][]float64, len(inputs))
	for i, input := range inputs {
		vectors[i] = hashEmbedding(input)
	}
	return vectors, nil
}

func hashEmbedding(input string) []float64 {
	vector := make([]float64, embedderDim)
	words := strings.FieldsFunc(strings.ToLower(input), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r > 0x7F)
	})
	for _, word := range words {
		digest := sha256.Sum256([]byte(word))
		index := int(binaryBeUint(digest[:4]) % uint64(embedderDim))
		vector[index]++
	}
	norm := 0.0
	for _, value := range vector {
		norm += value * value
	}
	if norm == 0 {
		return vector
	}
	inv := 1 / math.Sqrt(norm)
	for i := range vector {
		vector[i] *= inv
	}
	return vector
}

func binaryBeUint(b []byte) uint64 {
	var value uint64
	for _, byteValue := range b {
		value = value<<8 | uint64(byteValue)
	}
	return value
}
