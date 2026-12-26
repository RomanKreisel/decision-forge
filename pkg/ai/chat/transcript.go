package chat

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/romankreisel/decision-forge/pkg/ai/provider"
	"github.com/romankreisel/decision-forge/pkg/config"
	"github.com/romankreisel/decision-forge/pkg/fsutil"
)

// transcriptPath returns the JSONL transcript path.
func (s *Service) transcriptPath() string {
	return filepath.Join(s.stateDir, transcriptFile)
}

// appendTurn appends one turn to the JSONL transcript. Appends are cheap and
// crash-safe; compaction and clear rewrite the file atomically.
func (s *Service) appendTurn(turn Turn) error {
	if s.initErr != nil {
		return s.initErr
	}
	s.transMu.Lock()
	defer s.transMu.Unlock()
	if err := fsutil.MkdirAllWithinRoot(s.projectRoot, s.stateDir, 0o755); err != nil {
		return fmt.Errorf("create chat state directory: %w", err)
	}
	line, err := json.Marshal(turn)
	if err != nil {
		return fmt.Errorf("marshal chat turn: %w", err)
	}
	file, err := fsutil.OpenFileWithinRoot(s.projectRoot, s.transcriptPath(), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("open chat transcript: %w", err)
	}
	defer file.Close()
	if _, err := file.Write(append(line, '\n')); err != nil {
		return fmt.Errorf("append chat turn: %w", err)
	}
	return nil
}

// loadTurns reads all persisted turns. A missing transcript is an empty
// conversation.
func (s *Service) loadTurns() ([]Turn, error) {
	if s.initErr != nil {
		return nil, s.initErr
	}
	file, err := fsutil.OpenWithinRoot(s.projectRoot, s.transcriptPath())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("open chat transcript: %w", err)
	}
	defer file.Close()
	var turns []Turn
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		var turn Turn
		if err := json.Unmarshal(line, &turn); err != nil {
			return nil, fmt.Errorf("parse chat transcript: %w", err)
		}
		turns = append(turns, turn)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read chat transcript: %w", err)
	}
	return turns, nil
}

// History returns the persisted conversation.
func (s *Service) History() ([]Turn, error) {
	s.transMu.Lock()
	defer s.transMu.Unlock()
	return s.loadTurns()
}

// Clear deletes the persisted conversation. Applied ADR/template contents and
// the change store stay; use Settle to keep pending changes and discard undo.
func (s *Service) Clear() error {
	if s.initErr != nil {
		return s.initErr
	}
	s.transMu.Lock()
	defer s.transMu.Unlock()
	if err := fsutil.RemoveWithinRoot(s.projectRoot, s.transcriptPath()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("clear chat transcript: %w", err)
	}
	if err := fsutil.RemoveWithinRoot(s.projectRoot, s.sessionPath()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("clear chat session: %w", err)
	}
	return nil
}

// Settle keeps every pending change and discards the undo store, then clears
// the transcript. It is refused while a run is active.
func (s *Service) Settle() (int, error) {
	if s.initErr != nil {
		return 0, s.initErr
	}
	// Hold the run guard across the settle so a new run cannot start between
	// the active check and the store deletion. A run already in progress still
	// refuses the clear.
	s.runMu.Lock()
	defer s.runMu.Unlock()
	if s.active {
		return 0, ErrRunActive
	}
	pending, err := s.changes.PendingCount()
	if err != nil {
		return 0, err
	}
	if err := s.changes.SettleAll(); err != nil {
		return 0, err
	}
	if err := s.Clear(); err != nil {
		return 0, err
	}
	return pending, nil
}

// compactIfNeeded summarizes the oldest transcript segment with one
// non-streaming provider call when the turn count exceeds the cap, replacing
// the segment with a single summary turn (atomic rewrite). It returns the
// provider usage so the run can charge compaction to the cost cap.
func (s *Service) compactIfNeeded(ctx context.Context, prov compactCompleter, cfg *config.Config) (provider.Usage, error) {
	s.transMu.Lock()
	defer s.transMu.Unlock()
	turns, err := s.loadTurns()
	if err != nil {
		return provider.Usage{}, err
	}
	if len(turns) <= CompactionTriggerTurns {
		return provider.Usage{}, nil
	}
	cut := len(turns) - CompactionKeepTurns
	segmentText, err := json.Marshal(turns[:cut])
	if err != nil {
		return provider.Usage{}, fmt.Errorf("marshal compacted segment: %w", err)
	}
	summaryText, usage, usageErr := prov.CompleteChat(ctx, cfg.EffectiveAIChatModel(), []provider.Message{
		{Role: provider.RoleSystem, Content: cfg.AICompactionPrompt},
		{Role: provider.RoleUser, Content: string(segmentText)},
	}, true)
	if usageErr != nil {
		// Compaction must not block chatting: keep the full transcript this
		// round and try again on a later turn.
		return provider.Usage{}, nil
	}
	summary := summaryText
	rewritten := make([]Turn, 0, CompactionKeepTurns+1)
	rewritten = append(rewritten, Turn{
		Role:      "summary",
		Content:   summary,
		Timestamp: s.now().UTC(),
	})
	rewritten = append(rewritten, turns[cut:]...)
	if err := s.rewriteTurns(rewritten); err != nil {
		return provider.Usage{}, err
	}
	return usage, nil
}

// rewriteTurns atomically replaces the transcript file.
func (s *Service) rewriteTurns(turns []Turn) error {
	if s.initErr != nil {
		return s.initErr
	}
	if err := fsutil.MkdirAllWithinRoot(s.projectRoot, s.stateDir, 0o755); err != nil {
		return fmt.Errorf("create chat state directory: %w", err)
	}
	var buf []byte
	for _, turn := range turns {
		line, err := json.Marshal(turn)
		if err != nil {
			return fmt.Errorf("marshal chat turn: %w", err)
		}
		buf = append(buf, line...)
		buf = append(buf, '\n')
	}
	return fsutil.WriteFileAtomicWithinRoot(s.projectRoot, s.transcriptPath(), buf, 0o644)
}

// compactCompleter is the non-streaming completion surface used for
// compaction (provider.Provider).
type compactCompleter interface {
	CompleteChat(ctx context.Context, model string, messages []provider.Message, jsonResponseFormat bool) (string, provider.Usage, error)
}

// configCompaction is the config surface compaction needs.
type configCompaction interface {
	GetChatModel() string
	GetCompactionPrompt() string
}
