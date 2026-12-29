package licenses

import (
	"strings"
	"testing"
)

func TestNoticesContainProjectAndThirdPartyLicenses(t *testing.T) {
	text := Notices()
	for _, want := range []string{
		"Copyright 2026 Roman Kreisel",
		"github.com/spf13/cobra",
		"swagger-ui-dist",
		"SIL Open Font License",
		"OFL-1.1",
		"Apache-2.0",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("Notices() missing %q", want)
		}
	}
}
