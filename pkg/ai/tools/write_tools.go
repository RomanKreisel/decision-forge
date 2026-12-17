package tools

import (
	"encoding/json"
	"fmt"
	"strings"
	"uuid"

	"github.com/romankreisel/decision-forge/pkg/adr"
)

// adrArgs is the shared document shape of a change. The *Set fields are
// internal presence markers for update_adr: an omitted field keeps its current
// value, while an explicitly empty field clears it.
type adrArgs struct {
	ID             string          `json:"id"`
	Title          string          `json:"title"`
	Status         string          `json:"status"`
	SupersededBy   string          `json:"supersededBy"`
	Date           string          `json:"date"`
	DecisionMakers []roleMemberArg `json:"decision-makers"`
	Consulted      []roleMemberArg `json:"consulted"`
	Informed       []roleMemberArg `json:"informed"`
	Notes          string          `json:"notes"`
	Labels         []string        `json:"labels"`
	Body           string          `json:"body"`

	titleSet          bool
	statusSet         bool
	supersededBySet   bool
	dateSet           bool
	decisionMakersSet bool
	consultedSet      bool
	informedSet       bool
	notesSet          bool
	labelsSet         bool
	bodySet           bool
}

// roleMemberArg is one person in a MADR role from the model.
type roleMemberArg struct {
	Name   string `json:"name"`
	Email  string `json:"email"`
	Stance string `json:"stance,omitempty"`
}

// updateAdrPatch is the presence-aware argument shape of update_adr. A nil
// field was omitted and keeps the current value; a pointer to an empty value
// clears it. This is what lets an update un-supersede an ADR.
type updateAdrPatch struct {
	Reference      string           `json:"reference"`
	Title          *string          `json:"title"`
	Status         *string          `json:"status"`
	SupersededBy   *string          `json:"supersededBy"`
	Date           *string          `json:"date"`
	DecisionMakers *[]roleMemberArg `json:"decision-makers"`
	Consulted      *[]roleMemberArg `json:"consulted"`
	Informed       *[]roleMemberArg `json:"informed"`
	Notes          *string          `json:"notes"`
	Labels         *[]string        `json:"labels"`
	Body           *string          `json:"body"`
	Summary        string           `json:"summary"`
}

// hasChanges reports whether the patch names at least one field. A call that
// carries only the reference and summary is a no-op; rejecting it up front
// gives the model a chance to send the body instead of retrying blindly.
func (p updateAdrPatch) hasChanges() bool {
	return p.Title != nil || p.Status != nil || p.SupersededBy != nil ||
		p.Date != nil || p.DecisionMakers != nil || p.Consulted != nil ||
		p.Informed != nil || p.Notes != nil || p.Labels != nil || p.Body != nil
}

// toArgs converts the patch into the internal change shape while recording
// which fields were present.
func (p updateAdrPatch) toArgs() adrArgs {
	var args adrArgs
	args.titleSet = p.Title != nil
	if p.Title != nil {
		args.Title = *p.Title
	}
	args.statusSet = p.Status != nil
	if p.Status != nil {
		args.Status = *p.Status
	}
	args.supersededBySet = p.SupersededBy != nil
	if p.SupersededBy != nil {
		args.SupersededBy = *p.SupersededBy
	}
	args.dateSet = p.Date != nil
	if p.Date != nil {
		args.Date = *p.Date
	}
	args.decisionMakersSet = p.DecisionMakers != nil
	if p.DecisionMakers != nil {
		args.DecisionMakers = *p.DecisionMakers
	}
	args.consultedSet = p.Consulted != nil
	if p.Consulted != nil {
		args.Consulted = *p.Consulted
	}
	args.informedSet = p.Informed != nil
	if p.Informed != nil {
		args.Informed = *p.Informed
	}
	args.notesSet = p.Notes != nil
	if p.Notes != nil {
		args.Notes = *p.Notes
	}
	args.labelsSet = p.Labels != nil
	if p.Labels != nil {
		args.Labels = *p.Labels
	}
	args.bodySet = p.Body != nil
	if p.Body != nil {
		args.Body = *p.Body
	}
	return args
}

// statusesEnum is the allowed ADR status set for the schemas.
var statusesEnum = []string{"proposed", "accepted", "deprecated", "superseded", "rejected"}

// buildADR turns model arguments into an ADR document, defaulting the date to
// today when the model omits it.
func buildADR(deps Deps, args adrArgs) (*adr.ADR, error) {
	a := &adr.ADR{
		Frontmatter: adr.Frontmatter{
			ID:           strings.TrimSpace(args.ID),
			Status:       strings.TrimSpace(args.Status),
			SupersededBy: strings.TrimSpace(args.SupersededBy),
			Date:         strings.TrimSpace(args.Date),
			Notes:        args.Notes,
			Labels:       trimLabelArgs(args.Labels),
		},
		Title: strings.TrimSpace(args.Title),
		Body:  args.Body,
	}
	if a.Frontmatter.Date == "" {
		a.Frontmatter.Date = nowFn(deps).Format("2006-01-02")
	}
	a.Frontmatter.DecisionMakers = toRoleMembers(args.DecisionMakers)
	a.Frontmatter.Consulted = toRoleMembers(args.Consulted)
	a.Frontmatter.Informed = toRoleMembers(args.Informed)
	if a.Title == "" {
		return nil, fmt.Errorf("title is required")
	}
	if a.Frontmatter.Status == "" {
		return nil, fmt.Errorf("status is required")
	}
	if len(a.Frontmatter.DecisionMakers) == 0 {
		return nil, fmt.Errorf("at least one decision-maker is required")
	}
	return a, nil
}

func toRoleMembers(members []roleMemberArg) []adr.RoleMember {
	if len(members) == 0 {
		return nil
	}
	out := make([]adr.RoleMember, 0, len(members))
	for _, member := range members {
		out = append(out, adr.RoleMember{
			Name: strings.TrimSpace(member.Name), Email: strings.TrimSpace(member.Email), Stance: strings.TrimSpace(member.Stance),
		})
	}
	return out
}

// adrDocumentSchema is the JSON schema of one ADR document.
func adrDocumentSchema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"id":              map[string]any{"type": "string", "description": "Optional UUID v4; omit to let the server generate one"},
			"title":           map[string]any{"type": "string", "description": "Concise decision title"},
			"status":          map[string]any{"type": "string", "enum": statusesEnum, "description": "ADR lifecycle status"},
			"body":            map[string]any{"type": "string", "description": "Complete Markdown body (without frontmatter and without the H1 title line)"},
			"date":            map[string]any{"type": "string", "description": "Date in YYYY-MM-DD; defaults to today"},
			"notes":           map[string]any{"type": "string", "description": "Additional notes"},
			"labels":          map[string]any{"type": "array", "description": "Labels for this ADR; choose only from the project's label taxonomy", "items": map[string]any{"type": "string"}},
			"supersededBy":    map[string]any{"type": "string", "description": "adr:// reference of the superseding ADR, if any"},
			"decision-makers": roleMemberArraySchema("People who made the decision (at least one)"),
			"consulted":       roleMemberArraySchema("People consulted before the decision"),
			"informed":        roleMemberArraySchema("People kept informed about the decision"),
		},
	}
}

// roleMemberArraySchema is the JSON schema of one MADR role list.
func roleMemberArraySchema(description string) map[string]any {
	return map[string]any{
		"type":        "array",
		"description": description,
		"items": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"name":   map[string]any{"type": "string"},
				"email":  map[string]any{"type": "string"},
				"stance": map[string]any{"type": "string", "enum": []string{"agree", "disagree", "neutral"}, "description": "Optional; only valid for decision-makers"},
			},
			"required": []string{"name", "email"},
		},
	}
}

// adrWriteSchema builds the argument schema for one singular ADR write. The
// tools are split by action so the model never has to fill a oneOf batch
// envelope: create has no reference, update has a reference and optional
// fields, and supersede has both.
func adrWriteSchema(deps Deps, required []string, withReference, withSupersededBy bool) json.RawMessage {
	doc := adrDocumentSchema()
	props := doc["properties"].(map[string]any)
	if !withSupersededBy {
		delete(props, "supersededBy")
	}
	if withReference {
		props["reference"] = map[string]any{"type": "string", "description": "adr:// reference, filename, or UUID of the target ADR"}
	}
	if deps.Config != nil {
		if cfg, err := deps.Config(); err == nil && cfg != nil {
			allowed := cfg.EffectiveLabels()
			labelsSchema := props["labels"].(map[string]any)
			if len(allowed) > 0 {
				labelsSchema["items"] = map[string]any{"type": "string", "enum": allowed}
				labelsSchema["description"] = "Labels for this ADR; choose only from: " + strings.Join(allowed, ", ")
			} else {
				labelsSchema["maxItems"] = 0
				labelsSchema["description"] = "Labels for this ADR; the project defines no labels, so leave this empty"
			}
		}
	}
	props["summary"] = map[string]any{"type": "string", "description": "One-sentence summary of the change shown to the user"}
	encoded, err := json.Marshal(map[string]any{
		"type":                 "object",
		"properties":           props,
		"required":             required,
		"additionalProperties": false,
	})
	if err != nil {
		return json.RawMessage(`{"type":"object"}`)
	}
	return encoded
}

// adrChangeArg is one internal element of a planned ADR change set. The agent
// no longer sees this batch shape; singular tools build a one-element set.
type adrChangeArg struct {
	Operation string `json:"operation"`
	Reference string `json:"reference"`
	adrArgs
}

// adrChangeSetArgs is the internal call shape consumed by applyAdrChanges.
type adrChangeSetArgs struct {
	Changes []adrChangeArg `json:"changes"`
	Summary string         `json:"summary"`
}

// newUUID returns a fresh UUID v4: the injected seam when tests provide one,
// otherwise the real generator. ADR ids are server-owned so a model cannot
// invent a duplicate or malformed value.
func newUUID(deps Deps) string {
	if deps.NewUUID != nil {
		return deps.NewUUID()
	}
	return uuid.New().String()
}

// mergeArgs fills omitted fields from the current ADR. Presence markers keep an
// explicit empty string distinct from an omitted field, so update_adr can clear
// supersededBy or notes.
func mergeArgs(args adrArgs, current adr.ADR) adrArgs {
	if !args.titleSet {
		args.Title = current.Title
	}
	if !args.statusSet {
		args.Status = current.Frontmatter.Status
	}
	if !args.supersededBySet {
		args.SupersededBy = current.Frontmatter.SupersededBy
	}
	if !args.dateSet {
		args.Date = current.Frontmatter.Date
	}
	if !args.bodySet {
		args.Body = current.Body
	}
	if !args.notesSet {
		args.Notes = current.Frontmatter.Notes
	}
	if !args.labelsSet {
		args.Labels = current.Frontmatter.Labels
	}
	if !args.decisionMakersSet {
		args.DecisionMakers = roleMemberArgs(current.Frontmatter.DecisionMakers)
	}
	if !args.consultedSet {
		args.Consulted = roleMemberArgs(current.Frontmatter.Consulted)
	}
	if !args.informedSet {
		args.Informed = roleMemberArgs(current.Frontmatter.Informed)
	}
	return args
}

func trimLabelArgs(labels []string) []string {
	if len(labels) == 0 {
		return nil
	}
	out := make([]string, len(labels))
	for i, label := range labels {
		out[i] = strings.TrimSpace(label)
	}
	return out
}

func roleMemberArgs(members []adr.RoleMember) []roleMemberArg {
	if len(members) == 0 {
		return nil
	}
	out := make([]roleMemberArg, 0, len(members))
	for _, member := range members {
		out = append(out, roleMemberArg{Name: member.Name, Email: member.Email, Stance: member.Stance})
	}
	return out
}

// templateSchema builds the argument schema for the template write tool.
func templateSchema() json.RawMessage {
	encoded, err := json.Marshal(map[string]any{
		"type": "object",
		"properties": map[string]any{
			"name":    map[string]any{"type": "string", "description": "Configured template name; omit for the primary template"},
			"content": map[string]any{"type": "string", "description": "Complete Markdown template content"},
			"summary": map[string]any{"type": "string", "description": "One-sentence summary of the change shown to the user"},
		},
		"required":             []string{"content", "summary"},
		"additionalProperties": false,
	})
	if err != nil {
		return json.RawMessage(`{"type":"object"}`)
	}
	return encoded
}
