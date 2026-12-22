package adr

import (
	"bytes"
	"fmt"

	"gopkg.in/yaml.v3"
)

// ErrLossyWrite reports that a write would drop content the app does not model
// (comments, unknown frontmatter keys, anchors, scalar styles). It is a
// refusal, not a warning: silently normalizing external content away is the
// defect this package exists to prevent.
var ErrLossyWrite = fmt.Errorf("write would discard unmodeled frontmatter content")

// cloneYAMLNode deep-copies a node tree so a failed or retried write cannot
// mutate the parsed representation held by the caller.
func cloneYAMLNode(n *yaml.Node) *yaml.Node {
	if n == nil {
		return nil
	}
	out := *n
	if len(n.Content) > 0 {
		out.Content = make([]*yaml.Node, len(n.Content))
		for i, child := range n.Content {
			out.Content[i] = cloneYAMLNode(child)
		}
	}
	return &out
}

// marshalingMapping returns the top-level mapping node of a parsed frontmatter
// document.
func marshalingMapping(doc *yaml.Node) (*yaml.Node, error) {
	node := doc
	if node == nil {
		return nil, fmt.Errorf("no parsed frontmatter")
	}
	if node.Kind == yaml.DocumentNode {
		if len(node.Content) == 0 {
			return &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}, nil
		}
		node = node.Content[0]
	}
	if node.Kind == yaml.ScalarNode && node.Tag == "!!null" {
		return &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}, nil
	}
	if node.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("frontmatter is not a mapping")
	}
	return node, nil
}

// setNodeValue replaces key's value in mapping, or appends the pair when the
// key is absent. Comments attached to the previous value survive.
func setNodeValue(mapping *yaml.Node, key string, value any) error {
	node := &yaml.Node{}
	if err := adrOps.encodeFrontmatterValue(key, node, value); err != nil {
		return fmt.Errorf("encode frontmatter value %q: %w", key, err)
	}
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value != key {
			continue
		}
		old := mapping.Content[i+1]
		// Keep the original scalar style (e.g. a quoted date) and comments.
		if old.Kind == yaml.ScalarNode && node.Kind == yaml.ScalarNode && old.Style != 0 {
			node.Style = old.Style
		}
		node.HeadComment = old.HeadComment
		node.LineComment = old.LineComment
		node.FootComment = old.FootComment
		mapping.Content[i+1] = node
		return nil
	}
	mapping.Content = append(mapping.Content,
		&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key},
		node,
	)
	return nil
}

// hasNodeKey reports whether mapping contains key.
func hasNodeKey(mapping *yaml.Node, key string) bool {
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == key {
			return true
		}
	}
	return false
}

// marshalPreserving rewrites only the modeled frontmatter fields in the parsed
// node tree and re-emits the document with the file's original line ending and
// BOM. Comments, key order, unknown keys, anchors, and scalar styles survive;
// formatting may normalize once, then stays stable.
func marshalPreserving(a *ADR) ([]byte, error) {
	doc := cloneYAMLNode(a.raw.frontmatter)
	mapping, err := marshalingMapping(doc)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrLossyWrite, err)
	}

	if err := setNodeValue(mapping, "id", a.Frontmatter.ID); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrLossyWrite, err)
	}
	if err := setNodeValue(mapping, "status", a.Frontmatter.Status); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrLossyWrite, err)
	}
	if err := setNodeValue(mapping, "date", a.Frontmatter.Date); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrLossyWrite, err)
	}

	// Optional fields stay absent when the file omitted them and the value is
	// empty, so a save does not add keys the external author never wrote.
	if a.Frontmatter.SupersededBy != "" || hasNodeKey(mapping, "supersededBy") {
		if err := setNodeValue(mapping, "supersededBy", a.Frontmatter.SupersededBy); err != nil {
			return nil, fmt.Errorf("%w: %v", ErrLossyWrite, err)
		}
	}
	for _, role := range []struct {
		key     string
		members []RoleMember
	}{
		{key: "decision-makers", members: a.Frontmatter.DecisionMakers},
		{key: "consulted", members: a.Frontmatter.Consulted},
		{key: "informed", members: a.Frontmatter.Informed},
	} {
		if len(role.members) > 0 || hasNodeKey(mapping, role.key) {
			if err := setNodeValue(mapping, role.key, role.members); err != nil {
				return nil, fmt.Errorf("%w: %v", ErrLossyWrite, err)
			}
		}
	}
	if a.Frontmatter.Notes != "" || hasNodeKey(mapping, "notes") {
		if err := setNodeValue(mapping, "notes", a.Frontmatter.Notes); err != nil {
			return nil, fmt.Errorf("%w: %v", ErrLossyWrite, err)
		}
	}
	if len(a.Frontmatter.Labels) > 0 || hasNodeKey(mapping, "labels") {
		labels := normalizeLabels(a.Frontmatter.Labels)
		if labels == nil {
			labels = []string{}
		}
		if err := setNodeValue(mapping, "labels", labels); err != nil {
			return nil, fmt.Errorf("%w: %v", ErrLossyWrite, err)
		}
	}

	var fmBuf bytes.Buffer
	enc := adrOps.newYAMLEncoder(&fmBuf)
	enc.SetIndent(2)
	if err := enc.Encode(doc); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrLossyWrite, err)
	}
	if err := enc.Close(); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrLossyWrite, err)
	}

	return composeADR(a.Title, a.Body, quotedDateRe.ReplaceAll(fmBuf.Bytes(), []byte("date: $1")), a.raw.eol, a.raw.bom), nil
}

// unknownFrontmatterKeys returns the frontmatter keys the app does not model.
// They are preserved on write (F16) and reported as lint warnings so a typo is
// visible without being destructive.
func (a *ADR) unknownFrontmatterKeys() []string {
	if a.raw == nil || a.raw.frontmatter == nil {
		return nil
	}
	mapping, err := marshalingMapping(a.raw.frontmatter)
	if err != nil {
		return nil
	}
	modeled := map[string]bool{
		"id": true, "status": true, "supersededBy": true, "date": true,
		"decision-makers": true, "consulted": true, "informed": true, "notes": true,
		"labels": true,
	}
	var unknown []string
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		key := mapping.Content[i].Value
		if !modeled[key] {
			unknown = append(unknown, key)
		}
	}
	return unknown
}

// composeADR assembles the on-disk shape: frontmatter delimiters, the H1 title,
// and the body, using the requested line ending and optional BOM.
func composeADR(title, body string, fmBytes []byte, eol string, bom bool) []byte {
	var buf bytes.Buffer
	if bom {
		buf.WriteString("\uFEFF")
	}
	buf.WriteString("---\n")
	buf.Write(fmBytes)
	buf.WriteString("---\n\n# ")
	buf.WriteString(title)
	buf.WriteString("\n")
	if body != "" {
		buf.WriteString("\n")
		buf.WriteString(body)
	}
	out := buf.Bytes()
	if eol == "\r\n" {
		out = bytes.ReplaceAll(out, []byte("\n"), []byte("\r\n"))
	}
	return out
}
