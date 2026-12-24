package install

import (
	_ "embed"
	"encoding/json"
	"slices"
)

// Plugin is a published plugin, as its manifest says it.
type Plugin struct {
	ID          string   `json:"id"`
	Package     string   `json:"package"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Category    string   `json:"category"`
	Needs       []string `json:"needs,omitempty"`
}

// The published plugins of Daive, written from their manifests by
// `DAIVE_REPO=../daive go test ./internal/install -update`; without -update, the test fails when
// they no longer agree with that checkout.
//
//go:embed plugins.json
var published []byte

// Plugins are those a new project may list, by category, then by name.
func Plugins() []Plugin {
	var plugins []Plugin
	if err := json.Unmarshal(published, &plugins); err != nil {
		panic(err)
	}
	return plugins
}

// withNeeds is what picking ids lists, with the plugins they need, in the order of all; added are
// those nobody picked.
func withNeeds(all []Plugin, ids []string) (listed, added []Plugin) {
	wanted := map[string]bool{}
	var want func(id string)
	want = func(id string) {
		if wanted[id] {
			return
		}
		wanted[id] = true
		for _, plugin := range all {
			if plugin.ID == id {
				for _, needed := range plugin.Needs {
					want(needed)
				}
			}
		}
	}
	for _, id := range ids {
		want(id)
	}
	for _, plugin := range all {
		if !wanted[plugin.ID] {
			continue
		}
		listed = append(listed, plugin)
		if !slices.Contains(ids, plugin.ID) {
			added = append(added, plugin)
		}
	}
	return listed, added
}
