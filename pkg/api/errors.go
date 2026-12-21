package api

import (
	"errors"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/romankreisel/decision-forge/pkg/adr"
	"github.com/romankreisel/decision-forge/pkg/fsutil"
)

// MapRepositoryError converts repository errors to RFC 9457 Huma problem
// responses following the project's single error taxonomy:
//
//	412 content changed (If-Match mismatch)
//	428 mutating request without If-Match
//	409 ambiguous or duplicate identity, missing confirmation, open journal
//	503 target held open by another process (Retry-After: 1)
//	400 validation
//	404 unknown ADR or attachment
func MapRepositoryError(err error) error {
	if err == nil {
		return nil
	}

	var partial *adr.PartialRenameError
	if errors.As(err, &partial) {
		return ProblemError(http.StatusConflict, "repository/partial_rename", err.Error())
	}
	var identity *adr.ErrIdentityDamaged
	if errors.As(err, &identity) {
		conflict := ProblemError(http.StatusConflict, "repository/identity_damaged", err.Error())
		if model, ok := conflict.(*huma.ErrorModel); ok {
			for _, c := range identity.Conflicts {
				model.Errors = append(model.Errors, &huma.ErrorDetail{
					Location: "path." + c.Code,
					Message:  c.Message,
					Value:    c.Path,
				})
			}
		}
		return conflict
	}
	var conflict *adr.ConflictError
	if errors.As(err, &conflict) {
		return ProblemError(http.StatusPreconditionFailed, "repository/conflict", err.Error())
	}
	var ambiguous *adr.ErrAmbiguousID
	if errors.As(err, &ambiguous) {
		return withConflicts(ProblemError(http.StatusConflict, "repository/ambiguous_id", err.Error()), ambiguous.Paths, "duplicate")
	}
	var duplicate *adr.ErrDuplicateIdentity
	if errors.As(err, &duplicate) {
		return withConflicts(ProblemError(http.StatusConflict, "repository/duplicate_identity", err.Error()), duplicate.Paths, "duplicate")
	}
	if errors.Is(err, adr.ErrPreconditionRequired) {
		return ProblemError(http.StatusPreconditionRequired, "repository/precondition_required", err.Error())
	}
	var busy *fsutil.ErrBusy
	if errors.As(err, &busy) {
		headers := http.Header{}
		headers.Set("Retry-After", "1")
		return huma.ErrorWithHeaders(ProblemError(http.StatusServiceUnavailable, "repository/busy", err.Error()), headers)
	}
	if errors.Is(err, adr.ErrIDImmutable) {
		return ProblemError(http.StatusBadRequest, "repository/id_immutable", err.Error())
	}
	if errors.Is(err, adr.ErrAlreadyExists) {
		return ProblemError(http.StatusConflict, "repository/already_exists", err.Error())
	}
	if errors.Is(err, adr.ErrLossyWrite) {
		return ProblemError(http.StatusBadRequest, "repository/lossy_write", err.Error())
	}
	if errors.Is(err, adr.ErrUnresolvedBodyLink) || errors.Is(err, adr.ErrUnresolvedSupersededBy) {
		return ProblemError(http.StatusBadRequest, "repository/unresolved_reference", err.Error())
	}
	if errors.Is(err, adr.ErrNotFound) {
		return ProblemError(http.StatusNotFound, "repository/not_found", err.Error())
	}
	if errors.Is(err, fsutil.ErrUnsafePath) {
		return ProblemError(http.StatusBadRequest, "repository/unsafe_path", err.Error())
	}
	return ProblemError(http.StatusInternalServerError, "repository/internal_error", err.Error())
}

// withConflicts attaches one error detail per conflicting path so clients can
// name the files involved in a 409 without parsing the message.
func withConflicts(err error, paths []string, role string) error {
	var model *huma.ErrorModel
	if !errors.As(err, &model) {
		return err
	}
	for _, path := range paths {
		model.Errors = append(model.Errors, &huma.ErrorDetail{
			Location: "path." + role,
			Message:  path,
			Value:    path,
		})
	}
	return model
}
