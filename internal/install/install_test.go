package install

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "write plugins.json from the manifests of DAIVE_REPO")

// The catalog is what the manifests of the published plugins say.
func TestCatalogIsTheManifests(t *testing.T) {
	repo := os.Getenv("DAIVE_REPO")
	if repo == "" {
		t.Skip("DAIVE_REPO names no checkout of daive to compare with")
	}
	if !filepath.IsAbs(repo) {
		// Read from the root of this repository, not from this package.
		repo = filepath.Join("..", "..", repo)
	}
	folders, err := filepath.Glob(filepath.Join(repo, "plugins", "*", "daive-plugin.json"))
	if err != nil || len(folders) == 0 {
		t.Fatalf("no plugin found in %s: %v", repo, err)
	}
	var plugins []Plugin
	for _, file := range folders {
		var manifest struct {
			ID, Name, Description, Category string
			Dependencies                    []string
		}
		var npm struct {
			Name    string
			Private bool
		}
		read(t, file, &manifest)
		read(t, filepath.Join(filepath.Dir(file), "package.json"), &npm)
		if npm.Private {
			continue
		}
		plugins = append(plugins, Plugin{manifest.ID, npm.Name, manifest.Name, manifest.Description, manifest.Category, manifest.Dependencies})
	}
	slices.SortFunc(plugins, func(a, b Plugin) int {
		return strings.Compare(a.Category+"/"+a.Name, b.Category+"/"+b.Name)
	})
	var want bytes.Buffer
	encoder := json.NewEncoder(&want)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(plugins); err != nil {
		t.Fatal(err)
	}
	if *update {
		if err := os.WriteFile("plugins.json", want.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	if !bytes.Equal(want.Bytes(), published) {
		t.Fatal("plugins.json is not what the manifests say: DAIVE_REPO=… go test ./internal/install -update")
	}
}

func read(t *testing.T, file string, into any) {
	t.Helper()
	text, err := os.ReadFile(file)
	if err == nil {
		err = json.Unmarshal(text, into)
	}
	if err != nil {
		t.Fatalf("%s: %v", file, err)
	}
}

func TestAPluginBringsThoseItNeeds(t *testing.T) {
	all := []Plugin{{ID: "a"}, {ID: "b", Needs: []string{"a"}}, {ID: "c", Needs: []string{"b"}}, {ID: "d"}}
	listed, added := withNeeds(all, []string{"c"})
	if ids(listed) != "a b c" || ids(added) != "a b" {
		t.Fatalf("listed %s, added %s", ids(listed), ids(added))
	}
}

func ids(plugins []Plugin) string {
	var all []string
	for _, plugin := range plugins {
		all = append(all, plugin.ID)
	}
	return strings.Join(all, " ")
}

func TestAProjectIsMadeInAFreeFolderOnly(t *testing.T) {
	folder := t.TempDir()
	if err := os.Mkdir(filepath.Join(folder, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := free(folder); err != nil {
		t.Fatalf("a new repository is refused: %v", err)
	}
	if err := os.WriteFile(filepath.Join(folder, "mine.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if free(folder) == nil {
		t.Fatal("a folder with files of mine is taken")
	}
}

func TestNameOf(t *testing.T) {
	for folder, want := range map[string]string{"/x/My Daive": "my-daive", "/x/été": "t", "/x/__": "my-daive", "/x/a_b": "a-b"} {
		if got := nameOf(folder); got != want {
			t.Errorf("%s is called %q, not %q", folder, got, want)
		}
	}
}

// script answers each question by its title, in order when it is asked again.
type script struct {
	t       *testing.T
	answers map[string][]string
}

func (s script) next(title string) string {
	s.t.Helper()
	left := s.answers[title]
	if len(left) == 0 {
		s.t.Fatalf("nothing answers %q", title)
	}
	s.answers[title] = left[1:]
	return left[0]
}

func (s script) line(ask line) (string, error) {
	answer := s.next(ask.title)
	if ask.valid != nil {
		if err := ask.valid(answer); err != nil {
			s.t.Fatalf("%q refuses %q: %v", ask.title, answer, err)
		}
	}
	return answer, nil
}
func (s script) pick(title, _ string, _ []choice) ([]string, error) {
	return strings.Fields(s.next(title)), nil
}
func (s script) choose(title, _ string, _ []choice) (string, error) { return s.next(title), nil }
func (s script) confirm(title, _ string) (bool, error)              { return s.next(title) == "yes", nil }

// fakeCommand stands for the project's `daive`: it answers each gesture with the next of replies,
// and keeps what it was told in the file it gives.
func fakeCommand(t *testing.T, questions, first string, replies ...string) (command, told string) {
	folder := t.TempDir()
	told = filepath.Join(folder, "told")
	var body strings.Builder
	fmt.Fprintf(&body, "#!/bin/sh\necho \"$@\" >> '%s.args'\n", told)
	fmt.Fprintf(&body, "if [ \"$2\" = questions ]; then echo '%s'; exit; fi\necho '%s'\n", questions, first)
	for _, reply := range replies {
		fmt.Fprintf(&body, "read -r line; printf '%%s\\n' \"$line\" >> '%s'; echo '%s'\n", told, reply)
	}
	command = filepath.Join(folder, "daive")
	if err := os.WriteFile(command, []byte(body.String()), 0o755); err != nil {
		t.Fatal(err)
	}
	return command, told
}

const forgeAndTracker = `{"plugins":[
{"plugin":"forge","name":"Forge","questions":[{"name":"url","kind":"url","label":"Address"},{"name":"token","kind":"secret","label":"Token","toAnswerOf":"url"}]},
{"plugin":"tracker","name":"Tracker","questions":[{"name":"apiKey","kind":"secret","label":"API key","to":"https://api.tracker.app/graphql"}]}]}`

const oneBridge = `{"vault":"new","bridges":[{"type":"vault/safe","label":"Safe","fields":[{"name":"url","label":"Address","default":"https://safe.app"},{"name":"key","label":"Key","secret":true}],"reference":{"label":"Its address","help":""}}]}`

func TestConfigureKeepsSettingsInTheConfigAndSecretsInTheVault(t *testing.T) {
	folder := t.TempDir()
	plugins := []Plugin{{ID: "forge", Package: "@daive/plugin-forge"}, {ID: "tracker", Package: "@daive/plugin-tracker"}}
	command, told := fakeCommand(t, strings.ReplaceAll(forgeAndTracker, "\n", ""), oneBridge,
		`{"ok":false,"why":"Too short."}`, `{"ok":true}`,
		`{"ok":false,"why":"The bridge refused your credentials."}`, `{"ok":true,"id":"b1"}`,
		`{"ok":true}`, `{"ok":true}`)
	var out bytes.Buffer
	err := configure(folder, command, plugins, script{t, map[string][]string{
		"Forge: Address":                {"https://forge.example.com"},
		"Make the vault now?":           {"yes"},
		"Choose the vault's passphrase": {"one", "short", "correct horse battery"},
		"The same again":                {"two", "short", "correct horse battery"},
		"Add a bridge to Safe?":         {"yes", "yes"},
		"What do you call this bridge?": {"Work", "Work"},
		"Work: Address":                 {"https://safe.app", "https://safe.app"},
		"Work: Key":                     {"wrong", "right"},
		"Forge: Token":                  {"b1"},
		"Forge: Token. Its address":     {"dev/FORGE"},
		"Tracker: API key":              {typed, "key-1234567890"},
	}}, &out)
	if err != nil {
		t.Fatal(err)
	}
	config, _ := os.ReadFile(filepath.Join(folder, "daive.config.ts"))
	if !strings.Contains(string(config), `["@daive/plugin-forge", {"url":"https://forge.example.com"}],`) {
		t.Errorf("the config is\n%s", config)
	}
	for _, private := range []string{"right", "key-1234567890", "correct horse"} {
		args, _ := os.ReadFile(told + ".args")
		for where, text := range map[string]string{"the config": string(config), "the screen": out.String(), "an argument": string(args)} {
			if strings.Contains(text, private) {
				t.Errorf("%s holds %q", where, private)
			}
		}
	}
	gestures, _ := os.ReadFile(told)
	lines := strings.Split(strings.TrimSpace(string(gestures)), "\n")
	want := []string{
		`{"do":"create","phrase":"short"}`,
		`{"do":"create","phrase":"correct horse battery"}`,
		`{"do":"bridge","fields":{"key":"wrong","url":"https://safe.app"},"label":"Work","type":"vault/safe"}`,
		`{"do":"bridge","fields":{"key":"right","url":"https://safe.app"},"label":"Work","type":"vault/safe"}`,
		`{"do":"secret","from":{"bridge":"b1","reference":"dev/FORGE"},"name":"token","owner":"forge","to":"https://forge.example.com","value":null}`,
		`{"do":"secret","from":null,"name":"apiKey","owner":"tracker","to":"https://api.tracker.app/graphql","value":"key-1234567890"}`,
	}
	if !slices.Equal(lines, want) {
		t.Errorf("the vault was told\n%s", gestures)
	}
	for _, why := range []string{"two different", "Too short.", "refused your credentials"} {
		if !strings.Contains(out.String(), why) {
			t.Errorf("the screen does not say %q:\n%s", why, out.String())
		}
	}
}

func TestConfigureLeavesForLaterWhatIsNotAnswered(t *testing.T) {
	folder := t.TempDir()
	command, told := fakeCommand(t, strings.ReplaceAll(forgeAndTracker, "\n", ""), `{"vault":"new","bridges":[]}`)
	err := configure(folder, command, nil, script{t, map[string][]string{
		"Forge: Address":      {""},
		"Make the vault now?": {"no"},
	}}, &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(told); err == nil {
		t.Error("the vault was told something")
	}
	if _, err := os.Stat(filepath.Join(folder, "daive.config.ts")); err == nil {
		t.Error("the config was written again for nothing")
	}
}
