package adr

// DiagnosticKind classifies a corpus entry the app saw but could not use.
type DiagnosticKind string

const (
	// DiagnosticUnparseable marks a file whose frontmatter or structure could
	// not be parsed. It is not listed, but it is reported instead of hidden.
	DiagnosticUnparseable DiagnosticKind = "unparseable"
	// DiagnosticSubdirectory marks a nested directory. Nested corpora are not
	// supported; the directory is reported and left untouched.
	DiagnosticSubdirectory DiagnosticKind = "subdirectory"
	// DiagnosticNonADRFile marks a Markdown file without an ADR identity (no
	// UUID). It is reported so the user can see why it is missing from the list.
	DiagnosticNonADRFile DiagnosticKind = "non-adr-file"
	// DiagnosticUnstable marks a file that kept changing while it was read.
	DiagnosticUnstable DiagnosticKind = "unstable-read"
	// DiagnosticSymlink marks a corpus entry that is a symbolic link or
	// Windows junction. The loader never follows links outside the ADR
	// directory.
	DiagnosticSymlink DiagnosticKind = "symlink"
	// DiagnosticTooLarge marks a file over the maximum size the loader reads.
	DiagnosticTooLarge DiagnosticKind = "file-too-large"
	// DiagnosticUppercaseExtension marks a Markdown file whose extension is not
	// the required lowercase .md. It is reported instead of silently skipped.
	DiagnosticUppercaseExtension DiagnosticKind = "uppercase-extension"
)

// Diagnostic describes one unusable corpus entry.
type Diagnostic struct {
	Path    string         `json:"path"`
	Kind    DiagnosticKind `json:"kind"`
	Message string         `json:"message"`
}
