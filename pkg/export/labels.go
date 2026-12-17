package export

import "strings"

// LabelView is one label rendered on an exported page, with its deterministic
// palette slot.
type LabelView struct {
	Name string
	Slot int
}

const labelPaletteSize = 12

// labelSlot returns a stable 0-based palette slot for a label name. The SPA's
// label-style.ts mirrors this exact FNV-1a implementation.
func labelSlot(name string) int {
	name = strings.TrimSpace(name)
	var hash uint32 = 2166136261
	for i := 0; i < len(name); i++ {
		hash ^= uint32(name[i])
		hash *= 16777619
	}
	return int(hash % labelPaletteSize)
}

// labelViews trims, de-duplicates, and maps labels to palette slots.
func labelViews(labels []string) []LabelView {
	if len(labels) == 0 {
		return nil
	}
	out := make([]LabelView, 0, len(labels))
	seen := make(map[string]bool, len(labels))
	for _, raw := range labels {
		name := strings.TrimSpace(raw)
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, LabelView{Name: name, Slot: labelSlot(name)})
	}
	return out
}

// labelNames returns the display names for machine-readable output.
func labelNames(labels []LabelView) []string {
	if len(labels) == 0 {
		return nil
	}
	out := make([]string, len(labels))
	for i, label := range labels {
		out[i] = label.Name
	}
	return out
}
