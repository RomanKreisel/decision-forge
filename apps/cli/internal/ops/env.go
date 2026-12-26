package ops

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"github.com/romankreisel/decision-forge/pkg/adrstore"
	"github.com/romankreisel/decision-forge/pkg/config"
)

// Project bundles the project root, ADR directory, configuration, and
// repository for a single-project workspace.
type Project struct {
	Root   string
	AdrDir string
	Config *config.Config
	Repo   *adrstore.FSAdrRepository
}

// EffectiveLabels returns the project's configured label taxonomy, falling
// back to the built-in default when no config was loaded.
func (p *Project) EffectiveLabels() []string {
	if p == nil || p.Config == nil {
		return config.DefaultLabels()
	}
	return p.Config.EffectiveLabels()
}

// Env bundles the I/O and helper dependencies that operations use, allowing
// them to be driven in tests or production.
type Env struct {
	Stdin        io.Reader
	Stdout       io.Writer
	Stderr       io.Writer
	EditorRunner func(*exec.Cmd) error
	IsTTY        func() bool
	StdoutIsTTY  func() bool
	StderrIsTTY  func() bool
	Project      func() (*Project, error)
}

func (e Env) colorEnabled(noColor bool) bool {
	return !noColor && e.StdoutIsTTY() && os.Getenv("NO_COLOR") == ""
}

func (e Env) openEditor(path string) error {
	editor := os.Getenv("VISUAL")
	if editor == "" {
		editor = os.Getenv("EDITOR")
	}
	if editor == "" {
		return fmt.Errorf("set $EDITOR or $VISUAL to edit ADRs")
	}

	fields := strings.Fields(editor)
	if len(fields) == 0 {
		return fmt.Errorf("set $EDITOR or $VISUAL to edit ADRs")
	}

	c := exec.Command(fields[0], append(fields[1:], path)...)
	c.Stdin = e.Stdin
	c.Stdout = e.Stdout
	c.Stderr = e.Stderr
	return e.EditorRunner(c)
}
