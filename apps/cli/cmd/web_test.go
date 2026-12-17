package cmd

import (
	"strings"
	"testing"
)

func TestWebCmd_OpenDocsFlagWiring(t *testing.T) {
	flag := webCmd.Flags().Lookup("open-docs")
	if flag == nil {
		t.Fatal("web command has no --open-docs flag")
	}
	if flag.DefValue != "false" {
		t.Errorf("default for --open-docs = %q, want %q", flag.DefValue, "false")
	}
	if flag.Usage != "Open the API docs in an additional browser tab" {
		t.Errorf("--open-docs usage = %q, want additional-tab wording", flag.Usage)
	}

	if err := webCmd.ParseFlags([]string{"--open-docs"}); err != nil {
		t.Fatalf("ParseFlags: %v", err)
	}
	got, err := webCmd.Flags().GetBool("open-docs")
	if err != nil {
		t.Fatalf("GetBool(open-docs): %v", err)
	}
	if !got {
		t.Error("--open-docs was set but GetBool returned false")
	}
}

func TestWebCmd_PortDefaultsToEphemeral(t *testing.T) {
	flag := webCmd.Flags().Lookup("port")
	if flag == nil {
		t.Fatal("web command has no --port flag")
	}
	if flag.DefValue != "0" {
		t.Errorf("default for --port = %q, want %q", flag.DefValue, "0")
	}
}

// TestWebCmd_HasNoAutoCloseFlags documents that the shipped behavior is "serve
// until stopped": the auto-close switches are gone on purpose, so nobody
// reintroduces them by accident.
func TestWebCmd_HasNoAutoCloseFlags(t *testing.T) {
	for _, name := range []string{"keep-alive", "auto-close-grace", "auto-close-startup-timeout"} {
		if flag := webCmd.Flags().Lookup(name); flag != nil {
			t.Errorf("web command still has the removed --%s flag", name)
		}
	}
}

func TestValidateStdio(t *testing.T) {
	tests := []struct {
		in      string
		want    string
		wantErr string
	}{
		{in: "", want: "human"},
		{in: "human", want: "human"},
		{in: "jsonl", want: "jsonl"},
		{in: "bogus", wantErr: `invalid --stdio value "bogus" (valid: human, jsonl)`},
	}

	for _, test := range tests {
		got, err := validateStdio(test.in)
		if test.wantErr != "" {
			if err == nil || err.Error() != test.wantErr {
				t.Errorf("validateStdio(%q) error = %v, want %q", test.in, err, test.wantErr)
			}
			continue
		}
		if err != nil {
			t.Errorf("validateStdio(%q): %v", test.in, err)
			continue
		}
		if got != test.want {
			t.Errorf("validateStdio(%q) = %q, want %q", test.in, got, test.want)
		}
	}
}

func TestWebCmd_StdioFlagWiring(t *testing.T) {
	flag := webCmd.Flags().Lookup("stdio")
	if flag == nil {
		t.Fatal("web command has no --stdio flag")
	}
	if flag.DefValue != "human" {
		t.Errorf("default for --stdio = %q, want %q", flag.DefValue, "human")
	}
	if flag.Usage != "Session control protocol: human or jsonl" {
		t.Errorf("--stdio usage = %q", flag.Usage)
	}

	t.Cleanup(func() {
		if err := webCmd.Flags().Set("stdio", "human"); err != nil {
			t.Fatalf("reset --stdio: %v", err)
		}
	})
	if err := webCmd.ParseFlags([]string{"--stdio=jsonl"}); err != nil {
		t.Fatalf("ParseFlags: %v", err)
	}
	got, err := webCmd.Flags().GetString("stdio")
	if err != nil {
		t.Fatalf("GetString(stdio): %v", err)
	}
	if got != "jsonl" {
		t.Errorf("--stdio = %q, want jsonl", got)
	}
}

// TestWebCmd_RejectsInvalidStdio proves the value is validated before any
// project lookup or listener startup: the error message is the only behavior.
func TestWebCmd_RejectsInvalidStdio(t *testing.T) {
	if err := webCmd.ParseFlags([]string{"--stdio=bogus"}); err != nil {
		t.Fatalf("ParseFlags: %v", err)
	}
	t.Cleanup(func() {
		if err := webCmd.Flags().Set("stdio", "human"); err != nil {
			t.Fatalf("reset --stdio: %v", err)
		}
	})

	err := webCmd.RunE(webCmd, nil)
	if err == nil {
		t.Fatal("RunE accepted --stdio=bogus")
	}
	if !strings.Contains(err.Error(), "invalid --stdio value") {
		t.Errorf("RunE error = %q, want invalid --stdio value", err)
	}
}
