package wreckdb

import (
	"strings"
	"unicode"
)

// LearnStoreID is the SQLite / learner key for a layout.
// When Session.trackId is reused across layouts (e.g. Moorfield Race vs Crash),
// the display name disambiguates so journeys are not mixed.
func LearnStoreID(trackID, trackName string) string {
	id := strings.TrimSpace(trackID)
	if id == "" {
		return ""
	}
	slug := slugLayoutName(trackName)
	if slug == "" {
		return id
	}
	return id + "#" + slug
}

// PreviewAssetID picks the track-preview PNG basename (no .png) for a layout.
// has reports whether "{id}.png" exists in the preview set. General heuristics —
// no per-track hardcodes: reverse / alt (crash|derby|…) / main (race|main|…).
func PreviewAssetID(trackID, trackName string, has func(string) bool) string {
	id := strings.TrimSpace(trackID)
	if id == "" {
		return ""
	}
	if has == nil {
		has = func(string) bool { return false }
	}
	name := strings.ToLower(strings.TrimSpace(trackName))
	base, _ := splitTrackLayoutID(id)

	if layoutNameWantsReverse(name) {
		for _, c := range reversePreviewCandidates(id, base) {
			if has(c) {
				return c
			}
		}
	}
	if layoutNameWantsAlt(name) {
		for _, c := range altPreviewCandidates(base, id) {
			if has(c) {
				return c
			}
		}
	}
	if layoutNameWantsMain(name) {
		main := base + "_1"
		if base != "" && has(main) {
			return main
		}
	}
	if has(id) {
		return id
	}
	if base != "" && has(base) {
		return base
	}
	return id
}

func slugLayoutName(s string) string {
	s = strings.TrimSpace(strings.ToLower(s))
	if s == "" {
		return ""
	}
	var b strings.Builder
	prevDash := false
	for _, r := range s {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
			prevDash = false
		default:
			if !prevDash && b.Len() > 0 {
				b.WriteByte('-')
				prevDash = true
			}
		}
	}
	out := strings.Trim(b.String(), "-")
	if len(out) > 80 {
		out = out[:80]
	}
	return out
}

func splitTrackLayoutID(id string) (base string, layout string) {
	// track11_1 → track11, 1 ; track02_1_rev → track02, 1_rev
	i := strings.IndexByte(id, '_')
	if i <= 0 || i >= len(id)-1 {
		return id, ""
	}
	// Prefer env prefix trackNN
	j := i
	for j > 0 && id[j-1] >= '0' && id[j-1] <= '9' {
		j--
	}
	if j > 0 && strings.HasPrefix(id[:j], "track") {
		return id[:i], id[i+1:]
	}
	return id[:i], id[i+1:]
}

func layoutNameWantsReverse(name string) bool {
	return strings.Contains(name, "reverse") ||
		strings.Contains(name, " reversed") ||
		strings.Contains(name, "(rev)") ||
		strings.HasSuffix(name, " rev")
}

func layoutNameWantsAlt(name string) bool {
	for _, w := range []string{"crash", "crasher", "derby", "suicide", "deathmatch", "figure 8", "figure-8", "figure8"} {
		if strings.Contains(name, w) {
			return true
		}
	}
	return false
}

func layoutNameWantsMain(name string) bool {
	if layoutNameWantsAlt(name) || layoutNameWantsReverse(name) {
		return false
	}
	for _, w := range []string{"race", "racer", "main", "circuit", "route", "oval", "sprint"} {
		if strings.Contains(name, w) {
			return true
		}
	}
	return false
}

func reversePreviewCandidates(id, base string) []string {
	var out []string
	if strings.HasSuffix(id, "_rev") {
		out = append(out, id)
	} else {
		out = append(out, id+"_rev")
	}
	if base != "" {
		out = append(out, base+"_1_rev", base+"_2_rev")
	}
	return out
}

func altPreviewCandidates(base, id string) []string {
	var out []string
	if base == "" {
		return []string{id}
	}
	// Prefer higher layout indices typical of crash/derby variants.
	for _, n := range []string{"2", "3", "4", "5", "6"} {
		out = append(out, base+"_"+n)
	}
	out = append(out, id)
	return out
}
