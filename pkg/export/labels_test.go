package export

import (
	"slices"
	"testing"
)

// These vectors are mirrored by the SPA's label-style.spec.ts. Changing the
// hash or the palette size is a visual change and must update both tests.
func TestLabelSlotGoldenVectors(t *testing.T) {
	cases := map[string]int{
		"Security":    7,
		"Performance": 9,
		"Process":     2,
		"Data":        1,
		"Technology":  7,
		"AI":          11,
		"UX":          8,
		"Integration": 5,
	}
	for name, want := range cases {
		if got := labelSlot(name); got != want {
			t.Errorf("labelSlot(%q) = %d, want %d", name, got, want)
		}
		if got := labelSlot("  " + name + "  "); got != want {
			t.Errorf("labelSlot(trimmed %q) = %d, want %d", name, got, want)
		}
	}
}

func TestLabelSlotIsStableAndInRange(t *testing.T) {
	for _, name := range []string{"Security", "Performance", "Data", "custom label", "", "Ärger"} {
		first := labelSlot(name)
		if first < 0 || first >= labelPaletteSize {
			t.Fatalf("labelSlot(%q) = %d, want 0..%d", name, first, labelPaletteSize-1)
		}
		if second := labelSlot(name); second != first {
			t.Fatalf("labelSlot(%q) is not stable: %d then %d", name, first, second)
		}
	}
}

func TestLabelViewsTrimDedupeAndMapSlots(t *testing.T) {
	views := labelViews([]string{" Security ", "Security", "", "Data"})
	if len(views) != 2 {
		t.Fatalf("labelViews = %+v, want two unique labels", views)
	}
	if views[0].Name != "Security" || views[1].Name != "Data" {
		t.Fatalf("labelViews names = %v", views)
	}
	if names := labelNames(views); !slices.Equal(names, []string{"Security", "Data"}) {
		t.Fatalf("labelNames = %v", names)
	}
}
