package adr

import (
	"fmt"

	"gopkg.in/yaml.v3"
)

// FrontmatterMapping returns the top-level mapping node of a parsed frontmatter
// document.
func FrontmatterMapping(doc *yaml.Node) (*yaml.Node, error) {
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

// unknownFrontmatterKeys returns the frontmatter keys the app does not model.
// They are preserved on write and reported as lint warnings so a typo is
// visible without being destructive.
func (a *ADR) unknownFrontmatterKeys() []string {
	shape, ok := a.Shape()
	if !ok || shape.Frontmatter == nil {
		return nil
	}
	mapping, err := FrontmatterMapping(shape.Frontmatter)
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
