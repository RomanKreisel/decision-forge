package adrtemplate

import "bytes"

// Replacement is a token-to-value substitution applied when rendering a
// template.
type Replacement struct {
	Token string
	Value string
}

// Render applies each replacement to tmpl, replacing every occurrence of the
// token with its value.
func Render(tmpl []byte, replacements []Replacement) []byte {
	out := tmpl
	for _, r := range replacements {
		out = bytes.ReplaceAll(out, []byte(r.Token), []byte(r.Value))
	}
	return out
}
