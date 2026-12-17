package ops

import (
	"slices"
	"testing"

	"github.com/romankreisel/decision-forge/pkg/adr"
	"github.com/romankreisel/decision-forge/pkg/config"
)

func TestHeuristicLabelsAssignsHighLevelLabels(t *testing.T) {
	tests := []struct {
		title string
		body  string
		want  string
	}{
		{title: "Document Architecture Decisions as ADRs", body: "Architecture decisions are documented as ADRs.", want: "Process"},
		{title: "ADR identity is the frontmatter UUID", body: "The UUID is the stable identity.", want: "Technology"},
		{title: "Serverless-First Backend Architecture", body: "Deploy the backend as serverless functions.", want: "Operations"},
		{title: "Secrets in the OS Keychain", body: "API keys live in the operating system keychain.", want: "Security"},
		{title: "Whole-Document Semantic Retrieval with an In-Memory Index", body: "Embed complete ADRs and keep the index in memory.", want: "AI"},
		{title: "Static ADR Site Export", body: "Export a static site with labels and search.", want: "Data"},
	}
	taxonomy := append(config.DefaultLabels(), "AI")
	for _, tt := range tests {
		labels := heuristicLabels(&adr.ADR{Title: tt.title, Body: tt.body}, taxonomy)
		if !slices.Contains(labels, tt.want) {
			t.Errorf("heuristicLabels(%q) = %v, want it to contain %q", tt.title, labels, tt.want)
		}
	}
}
