package api

import (
	"errors"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/romankreisel/decision-forge/pkg/adr"
	"github.com/romankreisel/decision-forge/pkg/fsutil"
)

// MapRepositoryError converts repository errors to Huma HTTP errors following
// the project's single error taxonomy:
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
		return huma.Error409Conflict(err.Error())
	}
	var identity *adr.ErrIdentityDamaged
	if errors.As(err, &identity) {
		var model *huma.ErrorModel
		if errors.As(huma.Error409Conflict(err.Error()), &model) {
			for _, c := range identity.Conflicts {
				model.Errors = append(model.Errors, &huma.ErrorDetail{
					Location: "path." + c.Code,
					Message:  c.Message,
					Value:    c.Path,
				})
			}
			return model
		}
		return huma.Error409Conflict(err.Error())
	}
	var conflict *adr.ConflictError
	if errors.As(err, &conflict) {
		return huma.Error412PreconditionFailed(err.Error())
	}
	var ambiguous *adr.ErrAmbiguousID
	if errors.As(err, &ambiguous) {
		return withConflicts(huma.Error409Conflict(err.Error()), ambiguous.Paths, "duplicate")
	}
	var duplicate *adr.ErrDuplicateIdentity
	if errors.As(err, &duplicate) {
		role := "duplicate"
		return withConflicts(huma.Error409Conflict(err.Error()), duplicate.Paths, role)
	}
	if errors.Is(err, adr.ErrPreconditionRequired) {
		return huma.Error428PreconditionRequired(err.Error())
	}
	var busy *fsutil.ErrBusy
	if errors.As(err, &busy) {
		headers := http.Header{}
		headers.Set("Retry-After", "1")
		return huma.ErrorWithHeaders(huma.Error503ServiceUnavailable(err.Error()), headers)
	}
	if errors.Is(err, adr.ErrIDImmutable) {
		return huma.Error400BadRequest(err.Error())
	}
	if errors.Is(err, adr.ErrAlreadyExists) {
		return huma.Error409Conflict(err.Error())
	}
	if errors.Is(err, adr.ErrLossyWrite) {
		return huma.Error400BadRequest(err.Error())
	}
	if errors.Is(err, adr.ErrUnresolvedBodyLink) || errors.Is(err, adr.ErrUnresolvedSupersededBy) {
		return huma.Error400BadRequest(err.Error())
	}
	if errors.Is(err, adr.ErrNotFound) {
		return huma.Error404NotFound(err.Error())
	}
	return huma.Error500InternalServerError(err.Error())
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
