package racefeed

import (
	_ "embed"
	"encoding/json"
	"strings"
)

// AlwaysMedic is a built-in medic from always_medics.json (not stored in settings.json).
// Remapped to a race slot by player name; cannot be unmarked.
type AlwaysMedic struct {
	Name string `json:"name"`
	Why  string `json:"why"`
}

//go:embed always_medics.json
var alwaysMedicsJSON []byte

// AlwaysMedicList is loaded from always_medics.json at init. Edit that file to extend.
var AlwaysMedicList = loadAlwaysMedics(alwaysMedicsJSON)

func loadAlwaysMedics(raw []byte) []AlwaysMedic {
	var list []AlwaysMedic
	if err := json.Unmarshal(raw, &list); err != nil {
		panic("racefeed: always_medics.json: " + err.Error())
	}
	out := make([]AlwaysMedic, 0, len(list))
	seen := make(map[string]struct{}, len(list))
	for _, m := range list {
		name := strings.TrimSpace(m.Name)
		if name == "" {
			continue
		}
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		m.Name = name
		m.Why = strings.TrimSpace(m.Why)
		out = append(out, m)
	}
	return out
}

func alwaysMedicNameSet() map[string]struct{} {
	set := make(map[string]struct{}, len(AlwaysMedicList))
	for _, m := range AlwaysMedicList {
		set[m.Name] = struct{}{}
	}
	return set
}

func isAlwaysMedicName(name string) bool {
	name = strings.TrimSpace(name)
	if name == "" {
		return false
	}
	_, ok := alwaysMedicNameSet()[name]
	return ok
}

// AlwaysMedics returns a copy of the built-in list for snapshots / UI.
func AlwaysMedics() []AlwaysMedic {
	if len(AlwaysMedicList) == 0 {
		return nil
	}
	out := make([]AlwaysMedic, len(AlwaysMedicList))
	copy(out, AlwaysMedicList)
	return out
}
