package agent

import (
	"strings"
	"testing"

	"github.com/romankreisel/decision-forge/pkg/ai/provider"
)

func readToolMessage(id, ref string, elided bool) provider.Message {
	content := "body"
	if elided {
		content = elisionPrefix + "read was elided]"
	}
	return provider.Message{Role: provider.RoleTool, ToolCallID: id, Content: content}
}

func TestWriteGuardRequiresAReadOfTheTarget(t *testing.T) {
	guard := newWriteGuard()
	messages := []provider.Message{readToolMessage("read-1", "adr://a", false)}
	if ok, reason := guard.guardWrite(messages, "missing"); ok || !strings.Contains(reason, "re-read") {
		t.Fatalf("missing read = %v, %q; want a re-read refusal", ok, reason)
	}
	guard.recordRead(&ToolTarget{Reference: "adr://11111111-1111-4111-8111-111111111111/data.md", Title: "Target", Kind: "read"}, "read-1")
	messages = []provider.Message{readToolMessage("read-1", "adr://a", false)}
	if ok, reason := guard.guardWrite(messages, "11111111"); !ok {
		t.Fatalf("prefix read = %v, %q; want the read to match", ok, reason)
	}
}

func TestWriteGuardRefusesAnElidedRead(t *testing.T) {
	guard := newWriteGuard()
	ref := "adr://11111111-1111-4111-8111-111111111111/data.md"
	guard.recordRead(&ToolTarget{Reference: ref, Title: "Target", Kind: "read"}, "read-1")
	if ok, reason := guard.guardWrite([]provider.Message{readToolMessage("read-1", ref, true)}, ref); ok ||
		!strings.Contains(reason, "no longer in the working context") {
		t.Fatalf("elided read = %v, %q; want an elision refusal", ok, reason)
	}
}

func TestWriteGuardInvalidatesAReadAfterAWrite(t *testing.T) {
	guard := newWriteGuard()
	ref := "adr://11111111-1111-4111-8111-111111111111/data.md"
	guard.recordRead(&ToolTarget{Reference: ref, Title: "Target", Kind: "read"}, "read-1")
	guard.recordWrite(&ToolTarget{Reference: ref, Title: "Target", Kind: "update"})
	messages := []provider.Message{readToolMessage("read-1", ref, false)}
	if ok, reason := guard.guardWrite(messages, ref); ok || !strings.Contains(reason, "changed since") {
		t.Fatalf("stale read = %v, %q; want a stale-read refusal", ok, reason)
	}
}

func TestWriteGuardTreatsACreateAsAFreshRead(t *testing.T) {
	guard := newWriteGuard()
	ref := "adr://11111111-1111-4111-8111-111111111111/data.md"
	target := &ToolTarget{Reference: ref, Title: "Created", Kind: "create"}
	guard.recordRead(target, "create-1")
	guard.recordWrite(target)
	if ok, reason := guard.guardWrite([]provider.Message{readToolMessage("create-1", ref, false)}, ref); !ok {
		t.Fatalf("create read = %v, %q; want the created document to be usable", ok, reason)
	}
}

func TestWriteNeedsReadOnlyForBodyUpdatesAndSupersede(t *testing.T) {
	for _, test := range []struct {
		name string
		args string
		want bool
	}{
		{"update body", `{"reference":"a","body":"new"}`, true},
		{"update metadata", `{"reference":"a","status":"accepted"}`, false},
		{"update empty body", `{"reference":"a","body":""}`, true},
		{"update whitespace body", `{"reference":"a","body":"  \n\t"}`, true},
		{"supersede", `{"reference":"a","body":"new"}`, true},
		{"delete", `{"reference":"a"}`, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, got := writeNeedsRead("decision-forge."+testToolName(test.name), test.args)
			if got != test.want {
				t.Fatalf("writeNeedsRead = %v, want %v", got, test.want)
			}
		})
	}
}

func testToolName(testName string) string {
	switch testName {
	case "supersede":
		return "supersede_adr"
	case "delete":
		return "delete_adr"
	default:
		return "update_adr"
	}
}
