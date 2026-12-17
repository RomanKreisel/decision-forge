package cmd

import (
	"bytes"
	"strings"
	"sync"
)

// helpMu serializes the temporary output redirection used to render help. The
// root command tree is process-global and Help writes to the command's output.
var helpMu sync.Mutex

// HelpText renders the same help cobra prints for `dfcli ... --help`. The
// optional path selects a subcommand ("adr", "adr lint", "cleanup", ...); an
// empty path returns the root help. It is read-only and never executes a
// command's RunE.
func HelpText(path ...string) (string, error) {
	helpMu.Lock()
	defer helpMu.Unlock()

	target := rootCmd
	clean := make([]string, 0, len(path))
	for _, part := range path {
		if strings.TrimSpace(part) != "" {
			clean = append(clean, strings.TrimSpace(part))
		}
	}
	if len(clean) > 0 {
		found, _, err := rootCmd.Find(clean)
		if err != nil {
			return "", err
		}
		target = found
	}

	var buf bytes.Buffer
	target.SetOut(&buf)
	target.SetErr(&buf)
	defer func() {
		target.SetOut(nil)
		target.SetErr(nil)
	}()
	if err := target.Help(); err != nil {
		return "", err
	}
	return strings.TrimRight(buf.String(), "\n") + "\n", nil
}

// CommandNames returns the top-level command names, in registration order.
func CommandNames() []string {
	cmds := rootCmd.Commands()
	names := make([]string, 0, len(cmds))
	for _, cmd := range cmds {
		names = append(names, cmd.Name())
	}
	return names
}
