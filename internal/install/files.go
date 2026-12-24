package install

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/daive-assistant/daive-cli/internal/project"
)

// What a machine installs or keeps: Daive refuses to start while git would commit its state.
const gitignore = `node_modules/
.daive/
.daive-dev.json
.daive-sandbox.json
`

var notInName = regexp.MustCompile(`[^a-z0-9-]+`)

// nameOf is what a project in folder is called: a name npm takes too.
func nameOf(folder string) string {
	name := strings.Trim(notInName.ReplaceAllString(strings.ToLower(filepath.Base(folder)), "-"), "-")
	if name == "" {
		return "my-daive"
	}
	return name
}

// free says why no project can be made in folder, nil when it can: it is not there, or holds
// nothing but a repository.
func free(folder string) error {
	entries, err := os.ReadDir(folder)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.Name() != ".git" {
			return fmt.Errorf("%s already holds files: name a new folder", folder)
		}
	}
	return nil
}

// options are the settings the project fixes, by plugin id, then by name. Never a secret.
type options map[string]map[string]string

func writeProject(folder string, plugins []Plugin) error {
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return err
	}
	manifest := fmt.Sprintf(`{
  "name": %s,
  "private": true,
  "type": "module",
  "scripts": {
    "dev": "daive dev",
    "start": "daive start",
    "sandbox": "daive sandbox --seed ready"
  }
}
`, quoted(nameOf(folder)))
	for name, text := range map[string]string{
		"package.json": manifest,
		".gitignore":   gitignore,
	} {
		if err := os.WriteFile(filepath.Join(folder, name), []byte(text), 0o644); err != nil {
			return err
		}
	}
	return writeConfig(folder, plugins, nil)
}

func writeConfig(folder string, plugins []Plugin, fixed options) error {
	text := configOf(nameOf(folder), plugins, fixed)
	return os.WriteFile(filepath.Join(folder, project.ConfigFile), []byte(text), 0o644)
}

func configOf(name string, plugins []Plugin, fixed options) string {
	var lines strings.Builder
	for _, plugin := range plugins {
		if values := fixed[plugin.ID]; len(values) > 0 {
			fmt.Fprintf(&lines, "    [%s, %s],\n", quoted(plugin.Package), quoted(values))
		} else {
			fmt.Fprintf(&lines, "    %s,\n", quoted(plugin.Package))
		}
	}
	return fmt.Sprintf(`import { defineConfig } from "@daive/core"

export default defineConfig({
  name: %s,
  plugins: [
%s  ],
})
`, quoted(name), lines.String())
}

// quoted writes value as JSON, which TypeScript reads as it is.
func quoted(value any) string {
	var text bytes.Buffer
	encoder := json.NewEncoder(&text)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		panic(err)
	}
	return strings.TrimSpace(text.String())
}
