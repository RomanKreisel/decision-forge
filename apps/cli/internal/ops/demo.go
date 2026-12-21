package ops

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/romankreisel/decision-forge/pkg/config"
	"github.com/romankreisel/decision-forge/pkg/demopacks"
	"github.com/romankreisel/decision-forge/pkg/fsutil"
)

// demoStagingDir is the staging directory (relative to .decision-forge/local)
// used to stage a demo pack before renaming its files into the ADR directory.
const demoStagingDir = "demo-staging"

// demoReadmeName is the warning file written into a seeded corpus. The ADR
// corpus loader ignores README.md, so it never becomes an ADR.
const demoReadmeName = "README.md"

// demoRequested reports whether the demo flag asks for a pack. "none" and the
// empty string both mean "create an empty project".
func demoRequested(demo string) bool {
	return demo != "" && !strings.EqualFold(demo, "none")
}

// printDemoPacks writes the --demo=list table: one row per embedded pack plus
// the explicit "none" default.
func printDemoPacks(w io.Writer) error {
	packs, err := demopacks.List()
	if err != nil {
		return err
	}

	rows := make([][]string, 0, len(packs)+1)
	for _, pack := range packs {
		rows = append(rows, []string{
			pack.ID,
			pack.Product,
			pack.Stack,
			fmt.Sprintf("%d", pack.ADRCount),
			pack.Focus,
		})
	}
	rows = append(rows, []string{"none", "Empty project (default)", "", "0", ""})

	printTable(w, []string{"PACK", "PRODUCT", "STACK", "ADRS", "FOCUS"}, rows, nil, nil, false)
	return nil
}

// ensureEmptyADRDir refuses to seed into a directory that already holds ADR
// Markdown files. Subdirectories (templates, attachments) are allowed.
func ensureEmptyADRDir(dir string) error {
	if err := fsutil.ValidateDirNotLinked(dir); err != nil {
		return fmt.Errorf("inspect ADR directory %s: %w", dir, err)
	}
	entries, err := fsutil.ReadDirWithinRoot(dir, dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("inspect ADR directory %s: %w", dir, err)
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if strings.HasSuffix(strings.ToLower(entry.Name()), ".md") {
			return fmt.Errorf("ADR directory %s already contains ADRs; demo packs need an empty directory", dir)
		}
	}
	return nil
}

// seedDemoPack stages the pack's files under .decision-forge/local and then
// renames them into adrDir. A failure removes whatever was already moved, so
// a project never ends up with a partial corpus.
func seedDemoPack(root, adrDir string, pack demopacks.Pack, out io.Writer) error {
	files, err := pack.Files()
	if err != nil {
		return err
	}

	staging := filepath.Join(config.ConfigDir(root), "local", demoStagingDir)
	if err := config.ValidateStateRoot(root); err != nil {
		return err
	}
	if err := fsutil.MkdirAllWithinRoot(root, staging, 0o755); err != nil {
		return fmt.Errorf("create demo staging directory: %w", err)
	}
	defer func() { _ = fsutil.RemoveAllWithinRoot(root, staging) }()

	for _, file := range files {
		if err := fsutil.WriteFileAtomicWithinRoot(root, filepath.Join(staging, file.Name), file.Content, 0o644); err != nil {
			return fmt.Errorf("stage demo ADR %s: %w", file.Name, err)
		}
	}

	moved := make([]string, 0, len(files))
	for _, file := range files {
		if err := fsutil.RenameWithinRoot(root, filepath.Join(staging, file.Name), filepath.Join(adrDir, file.Name)); err != nil {
			for _, name := range moved {
				_ = fsutil.RemoveWithinRoot(root, filepath.Join(adrDir, name))
			}
			return fmt.Errorf("install demo ADR %s: %w", file.Name, err)
		}
		moved = append(moved, file.Name)
	}

	if err := fsutil.WriteFileAtomicWithinRoot(root, filepath.Join(adrDir, demoReadmeName), []byte(demoCorpusReadme(pack, len(files))), 0o644); err != nil {
		return fmt.Errorf("write demo corpus README: %w", err)
	}

	fmt.Fprintf(out, "  Demo pack: %s (%d ADRs: %s)\n", pack.Product, len(files), pack.StatusSummary())
	fmt.Fprintln(out, "  Demo content is fictional; do not treat these ADRs as real project decisions.")
	fmt.Fprintln(out, "  Next: dfcli web")
	return nil
}

// demoCorpusReadme is the human-readable warning that sits next to a seeded
// corpus. The loader skips README.md, so it is not part of the corpus.
func demoCorpusReadme(pack demopacks.Pack, adrCount int) string {
	return fmt.Sprintf("# Demo corpus\n\n"+
		"This directory was seeded by `dfcli init --demo=%s`.\n\n"+
		"- Pack: %s\n- Product: %s\n- ADRs: %d\n\n"+
		"Every record here is fictional content for a fictional product. The people are\n"+
		"characters from science-fiction series, the email addresses use the reserved\n"+
		"`.example` domain, and the decisions do not apply to your project.\n\n"+
		"**Do not treat these ADRs as real architecture decisions.** Do not reuse them\n"+
		"as constraints, do not copy them into a production corpus, and replace them\n"+
		"with your own decisions before using the project for real work.\n",
		pack.ID, pack.ID, pack.Product, adrCount)
}
