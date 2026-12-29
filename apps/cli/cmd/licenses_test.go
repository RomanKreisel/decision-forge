package cmd

import (
	"bytes"
	"strings"
	"testing"

	"github.com/romankreisel/decision-forge/pkg/licenses"
)

func TestLicensesCmd_PrintsEmbeddedNotices(t *testing.T) {
	buf := new(bytes.Buffer)
	rootCmd.SetOut(buf)
	rootCmd.SetErr(buf)
	defer func() {
		rootCmd.SetOut(nil)
		rootCmd.SetErr(nil)
	}()

	rootCmd.SetArgs([]string{"licenses"})
	if err := rootCmd.Execute(); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if got := buf.String(); got != licenses.Notices() {
		t.Fatalf("licenses output differs from embedded notices (%d bytes vs %d)", len(got), len(licenses.Notices()))
	}
	if !strings.Contains(buf.String(), "swagger-ui-dist") {
		t.Fatal("licenses output missing third-party notices")
	}
}
