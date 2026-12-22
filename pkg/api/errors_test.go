package api

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2"
	"github.com/romankreisel/decision-forge/pkg/adr"
	"github.com/romankreisel/decision-forge/pkg/fsutil"
)

func mappedProblem(t *testing.T, err error) *huma.ErrorModel {
	t.Helper()
	mapped := MapRepositoryError(err)
	if mapped == nil {
		t.Fatal("MapRepositoryError returned nil")
	}
	model, ok := mapped.(*huma.ErrorModel)
	if !ok {
		t.Fatalf("mapped error = %T, want *huma.ErrorModel", mapped)
	}
	return model
}

func TestMapRepositoryErrorTaxonomy(t *testing.T) {
	if got := MapRepositoryError(nil); got != nil {
		t.Fatalf("MapRepositoryError(nil) = %v, want nil", got)
	}

	damaged := &adr.ErrIdentityDamaged{Conflicts: []adr.IdentityConflict{
		{Path: "a.md", Code: "uuid_mismatch", Message: "filename disagrees"},
	}}
	model := mappedProblem(t, damaged)
	if model.Status != http.StatusConflict || len(model.Errors) != 1 || model.Errors[0].Location != "path.uuid_mismatch" {
		t.Fatalf("damaged identity problem = %+v", model)
	}

	ambiguous := mappedProblem(t, &adr.ErrAmbiguousID{UUID: "id", Paths: []string{"a.md", "b.md"}})
	if ambiguous.Status != http.StatusConflict || len(ambiguous.Errors) != 2 {
		t.Fatalf("ambiguous problem = %+v", ambiguous)
	}

	duplicate := mappedProblem(t, &adr.ErrDuplicateIdentity{Kind: "title", Value: "Same", Paths: []string{"a.md"}})
	if duplicate.Status != http.StatusConflict || len(duplicate.Errors) != 1 {
		t.Fatalf("duplicate problem = %+v", duplicate)
	}

	busy := MapRepositoryError(&fsutil.ErrBusy{Path: "a.md"})
	if busy == nil || !strings.Contains(busy.Error(), "locked by another process") {
		t.Fatalf("busy problem = %v", busy)
	}

	cases := []struct {
		err     error
		status  int
		problem string
	}{
		{&adr.PartialRenameError{UUID: "id", NewFilename: "new.md", Err: errors.New("rewrite")}, http.StatusConflict, "repository/partial_rename"},
		{&adr.ConflictError{UUID: "id"}, http.StatusPreconditionFailed, "repository/conflict"},
		{adr.ErrPreconditionRequired, http.StatusPreconditionRequired, "repository/precondition_required"},
		{adr.ErrIDImmutable, http.StatusBadRequest, "repository/id_immutable"},
		{adr.ErrAlreadyExists, http.StatusConflict, "repository/already_exists"},
		{adr.ErrLossyWrite, http.StatusBadRequest, "repository/lossy_write"},
		{fmt.Errorf("link: %w", adr.ErrUnresolvedBodyLink), http.StatusBadRequest, "repository/unresolved_reference"},
		{fmt.Errorf("link: %w", adr.ErrUnresolvedSupersededBy), http.StatusBadRequest, "repository/unresolved_reference"},
		{adr.ErrNotFound, http.StatusNotFound, "repository/not_found"},
		{fmt.Errorf("path: %w", fsutil.ErrUnsafePath), http.StatusBadRequest, "repository/unsafe_path"},
		{errors.New("boom"), http.StatusInternalServerError, "repository/internal_error"},
	}
	for _, tc := range cases {
		model := mappedProblem(t, tc.err)
		if model.Status != tc.status || model.Type != ProblemTypeURI(tc.problem) {
			t.Errorf("MapRepositoryError(%v) = status %d type %q, want %d %q", tc.err, model.Status, model.Type, tc.status, tc.problem)
		}
	}
}

func TestWithConflictsIgnoresNonProblemError(t *testing.T) {
	plain := errors.New("plain")
	if got := withConflicts(plain, []string{"a.md"}, "duplicate"); !errors.Is(got, plain) {
		t.Fatalf("withConflicts(plain) = %v, want original error", got)
	}
	problem := ProblemError(http.StatusConflict, "repository/duplicate_identity", "duplicate")
	withConflicts(problem, []string{"a.md", "b.md"}, "duplicate")
	model, ok := problem.(*huma.ErrorModel)
	if !ok || len(model.Errors) != 2 {
		t.Fatalf("withConflicts problem = %+v", problem)
	}
}
