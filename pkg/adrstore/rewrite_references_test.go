package adrstore

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRewriteReferences_NoRefs(t *testing.T) {
	dir := t.TempDir()

	writeADRFile(t, dir, "adr-one", "11111111-1111-4111-8111-111111111111", "ADR One", "proposed", "2026-07-01")
	writeADRFile(t, dir, "adr-two", "22222222-2222-4222-8222-222222222222", "ADR Two", "proposed", "2026-07-02")

	_, err := rewriteReferences(dir, "11111111-1111-4111-8111-111111111111", "adr-one_11111111-1111-4111-8111-111111111111.md", "adr-one-renamed_11111111-1111-4111-8111-111111111111.md", nil)
	if err != nil {
		t.Fatalf("rewriteReferences: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(dir, "adr-two_22222222-2222-4222-8222-222222222222.md"))
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if strings.Contains(string(data), "adr-one-renamed") {
		t.Error("file should not reference renamed file")
	}
}

func TestRewriteReferences_OneRef(t *testing.T) {
	dir := t.TempDir()

	writeADRFile(t, dir, "adr-one", "11111111-1111-4111-8111-111111111111", "ADR One", "proposed", "2026-07-01")
	writeADRFile(t, dir, "adr-two", "22222222-2222-4222-8222-222222222222", "ADR Two", "proposed", "2026-07-02")

	bodyFile := filepath.Join(dir, "adr-two_22222222-2222-4222-8222-222222222222.md")
	data, err := os.ReadFile(bodyFile)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	content := string(data)
	content = strings.Replace(content, "some-adr_00000000-0000-4000-8000-000000000000.md", "adr-one_11111111-1111-4111-8111-111111111111.md", 1)
	os.WriteFile(bodyFile, []byte(content), 0644)

	_, err = rewriteReferences(dir, "11111111-1111-4111-8111-111111111111", "adr-one_11111111-1111-4111-8111-111111111111.md", "adr-one-renamed_11111111-1111-4111-8111-111111111111.md", nil)
	if err != nil {
		t.Fatalf("rewriteReferences: %v", err)
	}

	data, err = os.ReadFile(bodyFile)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if !strings.Contains(string(data), "(adr-one-renamed_11111111-1111-4111-8111-111111111111.md)") {
		t.Error("reference should be updated to new filename")
	}
	if strings.Contains(string(data), "(adr-one_11111111-1111-4111-8111-111111111111.md)") {
		t.Error("old reference should not remain")
	}
}

func TestRewriteReferences_MultipleRefs(t *testing.T) {
	dir := t.TempDir()

	writeADRFile(t, dir, "adr-one", "11111111-1111-4111-8111-111111111111", "ADR One", "proposed", "2026-07-01")
	writeADRFile(t, dir, "adr-two", "22222222-2222-4222-8222-222222222222", "ADR Two", "proposed", "2026-07-02")

	bodyFile := filepath.Join(dir, "adr-two_22222222-2222-4222-8222-222222222222.md")
	data, err := os.ReadFile(bodyFile)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	content := string(data)
	content = strings.Replace(content, "(some-adr_00000000-0000-4000-8000-000000000000.md)",
		"(adr-one_11111111-1111-4111-8111-111111111111.md) and [again](adr-one_11111111-1111-4111-8111-111111111111.md)", 1)
	os.WriteFile(bodyFile, []byte(content), 0644)

	_, err = rewriteReferences(dir, "11111111-1111-4111-8111-111111111111", "adr-one_11111111-1111-4111-8111-111111111111.md", "adr-one-renamed_11111111-1111-4111-8111-111111111111.md", nil)
	if err != nil {
		t.Fatalf("rewriteReferences: %v", err)
	}

	data, err = os.ReadFile(bodyFile)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	updated := string(data)
	count := strings.Count(updated, "(adr-one-renamed_11111111-1111-4111-8111-111111111111.md)")
	if count != 2 {
		t.Errorf("expected 2 updated references, got %d", count)
	}
}

func TestRewriteReferences_MultipleFiles(t *testing.T) {
	dir := t.TempDir()

	writeADRFile(t, dir, "adr-one", "11111111-1111-4111-8111-111111111111", "ADR One", "proposed", "2026-07-01")

	for i := 0; i < 3; i++ {
		id := fmt.Sprintf("22222222-2222-4222-8222-22222222222%d", i)
		slug := fmt.Sprintf("adr-two-%d", i)
		writeADRFile(t, dir, slug, id, fmt.Sprintf("ADR Two %d", i), "proposed", "2026-07-02")

		bodyFile := filepath.Join(dir, slug+"_"+id+".md")
		data, err := os.ReadFile(bodyFile)
		if err != nil {
			t.Fatalf("ReadFile: %v", err)
		}
		content := string(data)
		content = strings.Replace(content, "(some-adr_00000000-0000-4000-8000-000000000000.md)",
			"(adr-one_11111111-1111-4111-8111-111111111111.md)", 1)
		os.WriteFile(bodyFile, []byte(content), 0644)
	}

	_, err := rewriteReferences(dir, "11111111-1111-4111-8111-111111111111", "adr-one_11111111-1111-4111-8111-111111111111.md", "adr-one-renamed_11111111-1111-4111-8111-111111111111.md", nil)
	if err != nil {
		t.Fatalf("rewriteReferences: %v", err)
	}

	for i := 0; i < 3; i++ {
		id := fmt.Sprintf("22222222-2222-4222-8222-22222222222%d", i)
		slug := fmt.Sprintf("adr-two-%d", i)
		bodyFile := filepath.Join(dir, slug+"_"+id+".md")
		data, err := os.ReadFile(bodyFile)
		if err != nil {
			t.Fatalf("ReadFile: %v", err)
		}
		if !strings.Contains(string(data), "(adr-one-renamed_11111111-1111-4111-8111-111111111111.md)") {
			t.Errorf("file %s should have updated reference", bodyFile)
		}
	}
}

func TestRewriteReferences_OldFilenameNotPresent(t *testing.T) {
	dir := t.TempDir()

	writeADRFile(t, dir, "adr-one", "11111111-1111-4111-8111-111111111111", "ADR One", "proposed", "2026-07-01")
	writeADRFile(t, dir, "adr-two", "22222222-2222-4222-8222-222222222222", "ADR Two", "proposed", "2026-07-02")

	_, err := rewriteReferences(dir, "11111111-1111-4111-8111-111111111111", "nonexistent_00000000-0000-0000-0000-000000000000.md", "renamed_00000000-0000-0000-0000-000000000000.md", nil)
	if err != nil {
		t.Fatalf("rewriteReferences: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(dir, "adr-two_22222222-2222-4222-8222-222222222222.md"))
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if strings.Contains(string(data), "renamed") {
		t.Error("file should not be modified")
	}
}

func TestRewriteReferences_SkipSelf(t *testing.T) {
	dir := t.TempDir()

	writeADRFile(t, dir, "adr-one", "11111111-1111-4111-8111-111111111111", "ADR One", "proposed", "2026-07-01")

	bodyFile := filepath.Join(dir, "adr-one_11111111-1111-4111-8111-111111111111.md")
	data, err := os.ReadFile(bodyFile)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	content := string(data)
	content = strings.Replace(content, "(some-adr_00000000-0000-4000-8000-000000000000.md)",
		"(adr-one_11111111-1111-4111-8111-111111111111.md)", 1)
	os.WriteFile(bodyFile, []byte(content), 0644)

	_, err = rewriteReferences(dir, "11111111-1111-4111-8111-111111111111", "adr-one_11111111-1111-4111-8111-111111111111.md", "adr-one-renamed_11111111-1111-4111-8111-111111111111.md", nil)
	if err != nil {
		t.Fatalf("rewriteReferences: %v", err)
	}

	data, err = os.ReadFile(bodyFile)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if !strings.Contains(string(data), "(adr-one_11111111-1111-4111-8111-111111111111.md)") {
		t.Error("self reference should not be rewritten")
	}
}

func TestRewriteReferences_AllReferenceForms(t *testing.T) {
	dir := t.TempDir()

	oldFilename := "adr-one_11111111-1111-4111-8111-111111111111.md"
	newFilename := "adr-one-renamed_11111111-1111-4111-8111-111111111111.md"
	writeADRFile(t, dir, "adr-one", "11111111-1111-4111-8111-111111111111", "ADR One", "proposed", "2026-07-01")
	writeADRFile(t, dir, "adr-two", "22222222-2222-4222-8222-222222222222", "ADR Two", "superseded", "2026-07-02")

	bodyFile := filepath.Join(dir, "adr-two_22222222-2222-4222-8222-222222222222.md")
	data, err := os.ReadFile(bodyFile)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	content := string(data)
	content = strings.Replace(content, "(some-adr_00000000-0000-4000-8000-000000000000.md)",
		"("+oldFilename+") and [ref]("+oldFilename+` "title") and [angle](<`+oldFilename+">)", 1)
	content = strings.Replace(content, "supersededBy: \"\"",
		"supersededBy: \"adr-one_11111111-1111-4111-8111-111111111111.md\"", 1)
	content += "\n[definition]: " + oldFilename + "\n\nAutolink <" + oldFilename + ">.\n"
	os.WriteFile(bodyFile, []byte(content), 0644)

	if _, err := rewriteReferences(dir, "11111111-1111-4111-8111-111111111111", oldFilename, newFilename, nil); err != nil {
		t.Fatalf("rewriteReferences: %v", err)
	}

	data, err = os.ReadFile(bodyFile)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	updated := string(data)
	if strings.Contains(updated, oldFilename) {
		t.Errorf("old filename still present after rewrite:\n%s", updated)
	}
	if strings.Count(updated, newFilename) != 6 {
		t.Errorf("expected 6 rewritten references, got %d:\n%s", strings.Count(updated, newFilename), updated)
	}
	if !strings.Contains(updated, `supersededBy: adr-one-renamed_11111111-1111-4111-8111-111111111111.md`) &&
		!strings.Contains(updated, `supersededBy: "adr-one-renamed_11111111-1111-4111-8111-111111111111.md"`) {
		t.Errorf("inbound supersededBy slug was not refreshed:\n%s", updated)
	}
}

func TestRewriteReferences_SkipsFencedCodeBlocks(t *testing.T) {
	dir := t.TempDir()

	const oldName = "adr-one_11111111-1111-4111-8111-111111111111.md"
	const newName = "adr-one-renamed_11111111-1111-4111-8111-111111111111.md"
	writeADRFile(t, dir, "adr-one", "11111111-1111-4111-8111-111111111111", "ADR One", "proposed", "2026-07-01")
	writeADRFile(t, dir, "adr-two", "22222222-2222-4222-8222-222222222222", "ADR Two", "proposed", "2026-07-02")

	bodyFile := filepath.Join(dir, "adr-two_22222222-2222-4222-8222-222222222222.md")
	data, err := os.ReadFile(bodyFile)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	content := strings.Replace(string(data), "some-adr_00000000-0000-4000-8000-000000000000.md", oldName, 1)
	content = strings.Replace(content, "## Relations", "Example:\n\n```md\n[example]("+oldName+")\n```\n\n## Relations", 1)
	if err := os.WriteFile(bodyFile, []byte(content), 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	if _, err := rewriteReferences(dir, "11111111-1111-4111-8111-111111111111", oldName, newName, nil); err != nil {
		t.Fatalf("rewriteReferences: %v", err)
	}

	data, err = os.ReadFile(bodyFile)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if !strings.Contains(string(data), "(<"+newName+">)") && !strings.Contains(string(data), "("+newName+")") {
		t.Error("the real reference should be updated to the new filename")
	}
	if !strings.Contains(string(data), "[example]("+oldName+")") {
		t.Error("a reference inside a fenced code block must not be rewritten")
	}
}
