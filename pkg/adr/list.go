package adr

import (
	"sort"
	"strings"
)

// ADRSummary is a condensed view of an ADR suitable for listing.
type ADRSummary struct {
	ShortID string
	Title   string
	Status  string
	Date    string
	UUID    string
}

// Summarize builds a sorted slice of ADRSummary values from the given ADRs,
// computing each summary's short ID and ordering results by date (newest
// first) then title.
func Summarize(adrs []*ADR) []ADRSummary {
	var uuids []string
	for _, a := range adrs {
		uuids = append(uuids, a.Frontmatter.ID)
	}

	summaries := make([]ADRSummary, len(adrs))
	for i, a := range adrs {
		summaries[i] = ADRSummary{
			Title:   a.Title,
			Status:  a.Frontmatter.Status,
			Date:    a.Frontmatter.Date,
			UUID:    a.Frontmatter.ID,
			ShortID: ShortestUniquePrefix(a.Frontmatter.ID, uuids),
		}
	}

	sort.Slice(summaries, func(i, j int) bool {
		if summaries[i].Date != summaries[j].Date {
			return summaries[i].Date > summaries[j].Date
		}
		return summaries[i].Title < summaries[j].Title
	})

	return summaries
}

// ShortestUniquePrefix returns the shortest case-insensitive prefix of target
// that uniquely identifies it among all. It returns target unchanged if no
// such prefix exists.
func ShortestUniquePrefix(target string, all []string) string {
	targetLower := strings.ToLower(target)
	for n := 1; n <= len(target); n++ {
		prefix := targetLower[:n]
		count := 0
		for _, s := range all {
			if strings.HasPrefix(strings.ToLower(s), prefix) {
				count++
			}
		}
		if count == 1 {
			return target[:n]
		}
	}
	return target
}
