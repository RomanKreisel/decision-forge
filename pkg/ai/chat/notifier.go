package chat

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/romankreisel/decision-forge/pkg/ai/tools"
)

// ChangeApplied forwards change.applied to the live stream with the change
// payload flat at the top level of the event JSON.
func (s *Service) ChangeApplied(event tools.ChangeEvent) {
	files := make([]ChangeFileCard, 0, len(event.Files))
	for _, file := range event.Files {
		files = append(files, ChangeFileCard{
			ID: file.ID, Path: file.Path, Target: file.Target, Operation: file.Operation,
			ADRUUID: file.ADRUUID, TemplateName: file.TemplateName,
			Added: file.Added, Removed: file.Removed, State: file.State,
		})
	}
	s.emitEvent(Event{
		Type: EventChangeApplied, GroupID: event.GroupID, Summary: event.Summary,
		Files: files, Added: event.Added, Removed: event.Removed,
		RevertibleIDs: event.RevertibleIDs, StaleIDs: event.StaleIDs, AutoKept: event.AutoKept,
	})
}

// UIOpen forwards a navigation request to the live stream (flat payload).
func (s *Service) UIOpen(event tools.UIOpenEvent) {
	s.emitEvent(Event{Type: EventUIOpen, Target: event.Target, Label: event.Label, URL: event.URL})
}

func (s *Service) emitEvent(event Event) {
	s.runMu.Lock()
	emit := s.emit
	s.runMu.Unlock()
	if emit != nil {
		emit(event)
	}
}

// AskDirtyTarget emits change.dirty-target and waits for the SPA's save or
// decline decision. A timeout is treated as a decline so the run cannot hang.
func (s *Service) AskDirtyTarget(ctx context.Context, adrID, title string) (tools.DirtyDecision, error) {
	s.runMu.Lock()
	emit := s.emit
	runID := s.runID
	decisions := s.decisionCh
	s.runMu.Unlock()
	if emit == nil || decisions == nil {
		return tools.DirtyDecline, fmt.Errorf("no active chat run")
	}
	emit(Event{Type: EventDirtyTarget, RunID: runID, AdrID: adrID, Title: title})
	select {
	case decision := <-decisions:
		return decision, nil
	case <-ctx.Done():
		return tools.DirtyDecline, ctx.Err()
	case <-time.After(dirtyTargetTimeout):
		return tools.DirtyDecline, nil
	}
}

// maxAnswerChars bounds one free-text answer so a pasted document cannot grow
// the model context without limit.
const maxAnswerChars = 20_000

// AskUser emits question.asked and waits for the SPA's validated answer. The
// question ID comes from the service's UUID generator. The run context
// (request cancellation or the wall-clock deadline) bounds the wait; there is
// no second, shorter timeout.
func (s *Service) AskUser(ctx context.Context, question tools.UserQuestion) (tools.UserAnswer, error) {
	if budget, ok := ctx.(interface {
		Pause()
		Resume()
	}); ok {
		budget.Pause()
		defer budget.Resume()
	}
	s.runMu.Lock()
	emit := s.emit
	runID := s.runID
	answers := s.questionCh
	if emit == nil || answers == nil {
		s.runMu.Unlock()
		return tools.UserAnswer{}, fmt.Errorf("no active chat run")
	}
	pending := &pendingQuestion{id: s.idGen(), question: question}
	s.question = pending
	s.runMu.Unlock()

	emit(Event{
		Type: EventQuestionAsked, RunID: runID, QuestionID: pending.id,
		Question: question.Question, Options: question.Options,
		AllowText: question.AllowText, Multiple: question.Multiple,
	})
	select {
	case answer := <-answers:
		s.closeQuestion(pending)
		return answer, nil
	case <-ctx.Done():
		if answer, ok := s.takeQueuedAnswer(pending, answers); ok {
			return answer, nil
		}
		return tools.UserAnswer{}, ctx.Err()
	}
}

// Answer validates and delivers one structured answer to a live run. A stale
// question ID, an unknown option, or text on an option-only question is
// refused so the model never receives an answer it did not ask for.
func (s *Service) Answer(runID, questionID string, answer tools.UserAnswer) error {
	s.runMu.Lock()
	channel := s.questionCh
	activeID := s.runID
	pending := s.question
	alreadyAnswered := s.answeredQuestion[questionID]
	if channel == nil || activeID != runID {
		s.runMu.Unlock()
		return ErrRunNotFound
	}
	if pending == nil || pending.id != questionID || pending.closed {
		s.runMu.Unlock()
		if alreadyAnswered {
			// A duplicate of a delivered answer is idempotent.
			return nil
		}
		return ErrRunNotFound
	}
	if err := validateUserAnswer(pending.question, answer); err != nil {
		s.runMu.Unlock()
		return err
	}
	select {
	case channel <- answer:
		// Close the question while holding the lock, so a simultaneous
		// ctx.Done path sees the queued answer instead of dropping it.
		pending.closed = true
		if s.question == pending {
			s.question = nil
		}
		if s.answeredQuestion == nil {
			s.answeredQuestion = map[string]bool{}
		}
		s.answeredQuestion[questionID] = true
		s.runMu.Unlock()
		return nil
	default:
		// A buffered answer is already waiting; the duplicate is ignored.
		s.runMu.Unlock()
		return nil
	}
}

// takeQueuedAnswer resolves the ctx.Done/answer race. If an answer was queued
// before the wait closed, it is delivered; otherwise the question is closed
// and the caller reports the cancellation.
func (s *Service) takeQueuedAnswer(pending *pendingQuestion, answers <-chan tools.UserAnswer) (tools.UserAnswer, bool) {
	s.runMu.Lock()
	closedByAnswer := pending.closed
	if !closedByAnswer {
		pending.closed = true
		if s.question == pending {
			s.question = nil
		}
	}
	s.runMu.Unlock()
	if !closedByAnswer {
		return tools.UserAnswer{}, false
	}
	select {
	case answer := <-answers:
		return answer, true
	default:
		return tools.UserAnswer{}, false
	}
}

// closeQuestion drops the pending question after an answer or context end.
func (s *Service) closeQuestion(pending *pendingQuestion) {
	s.runMu.Lock()
	pending.closed = true
	if s.question == pending {
		s.question = nil
	}
	s.runMu.Unlock()
}

// validateUserAnswer enforces the question's own contract.
func validateUserAnswer(question tools.UserQuestion, answer tools.UserAnswer) error {
	if answer.Skipped {
		return nil
	}
	if len(answer.Text) > maxAnswerChars {
		return fmt.Errorf("text answer is too long (%d characters; cap %d)", len(answer.Text), maxAnswerChars)
	}
	if !question.AllowText && strings.TrimSpace(answer.Text) != "" {
		return fmt.Errorf("this question does not accept a text answer")
	}
	if len(answer.Selected) > 0 {
		if !question.Multiple && len(answer.Selected) > 1 {
			return fmt.Errorf("this question accepts one option")
		}
		allowed := make(map[string]bool, len(question.Options))
		for _, option := range question.Options {
			allowed[option] = true
		}
		for _, selected := range answer.Selected {
			if !allowed[selected] {
				return fmt.Errorf("unknown option %q", selected)
			}
		}
	}
	if len(answer.Selected) == 0 && strings.TrimSpace(answer.Text) == "" {
		return fmt.Errorf("an answer is required")
	}
	return nil
}

// Decide answers a change.dirty-target question for a live run. A duplicate
// answer is ignored (idempotent).
func (s *Service) Decide(runID, action string) error {
	var decision tools.DirtyDecision
	switch action {
	case "save":
		decision = tools.DirtySave
	case "decline":
		decision = tools.DirtyDecline
	default:
		return fmt.Errorf("unknown decision %q", action)
	}
	s.runMu.Lock()
	channel := s.decisionCh
	activeID := s.runID
	s.runMu.Unlock()
	if channel == nil || activeID != runID {
		return ErrRunNotFound
	}
	select {
	case channel <- decision:
	default:
	}
	return nil
}
