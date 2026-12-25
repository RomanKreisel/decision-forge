package adr

// FixOptions scopes the fixer. UUIDs limits the rename step to the given
// ADRs; empty means the whole corpus. The reference pass always runs over the
// whole ADR directory because any file may link to a renamed target.
type FixOptions struct {
	UUIDs []string
}

// RenamedFile is one filename the fixer changed.
type RenamedFile struct {
	UUID string `json:"uuid"`
	From string `json:"from"`
	To   string `json:"to"`
}

// RemainingFinding is one finding that is still present after the fix.
type RemainingFinding struct {
	Path string `json:"path"`
	Finding
}

// FixReport describes what the fixer did and what it could not fix.
type FixReport struct {
	Renamed             []RenamedFile      `json:"renamed"`
	ReferencesRewritten []string           `json:"referencesRewritten"`
	Remaining           []RemainingFinding `json:"remaining"`
}

// Empty reports whether the fixer changed nothing.
func (r FixReport) Empty() bool {
	return len(r.Renamed) == 0 && len(r.ReferencesRewritten) == 0
}

// Fix kinds reported by ClassifyFix.
const (
	FixRenameTitle  = "rename-title"
	FixReference    = "reference"
	FixSupersededBy = "superseded-by"
	FixBodyLink     = "body-link"
)

// ClassifyFix is the single classifier behind every Fix count and control. idx
// is the corpus file index (reserved for resolution-aware rules); the current
// fixer rewrites filenames and UUID-driven references, so classification is by
// finding code and field.
func ClassifyFix(idx int, f Finding) (bool, string) {
	_ = idx
	switch f.Code {
	case "filenameTitleMismatch":
		return true, FixRenameTitle
	case "bodyLinkNotRelative", "bodyLinkUsesHttpAdrUrl":
		return true, FixBodyLink
	case "referenceSlugStale":
		if f.Field == "supersededBy" {
			return true, FixSupersededBy
		}
		return true, FixBodyLink
	case "referenceTargetNotFound":
		if f.Field == "supersededBy" {
			return true, FixSupersededBy
		}
		return true, FixBodyLink
	default:
		return false, ""
	}
}
