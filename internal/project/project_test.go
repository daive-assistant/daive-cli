package project

import (
	"os"
	"path/filepath"
	"testing"
)

func write(t *testing.T, file string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, nil, 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestRootIsTheNearestConfig(t *testing.T) {
	top := t.TempDir()
	write(t, filepath.Join(top, "site", ConfigFile))
	write(t, filepath.Join(top, "site", "plugins", "mine", "index.ts"))

	root, err := Root("", filepath.Join(top, "site", "plugins", "mine"))
	if err != nil || root != filepath.Join(top, "site") {
		t.Fatalf("got %q, %v", root, err)
	}
	if _, err := Root("", top); err == nil {
		t.Fatal("a folder outside any project was taken for one")
	}
	if root, _ := Root("site", top); root != filepath.Join(top, "site") {
		t.Fatalf("--project gave %q", root)
	}
}

func TestNamedReadsBothSpellingsTheLastOneSaid(t *testing.T) {
	for want, args := range map[string][]string{
		"":  {"dev", "--port", "6500"},
		"a": {"dev", "--project", "a"},
		"b": {"dev", "--project", "a", "--project=b"},
	} {
		if got := named(args); got != want {
			t.Errorf("%v named %q, not %q", args, got, want)
		}
	}
}

func TestCommandIsLookedForUpward(t *testing.T) {
	top := t.TempDir()
	root := filepath.Join(top, "examples", "site")
	write(t, filepath.Join(root, ConfigFile))
	if _, err := Command(root); err == nil {
		t.Fatal("a project that is not installed has a command")
	}
	write(t, filepath.Join(top, "node_modules", ".bin", "daive"))
	if command, err := Command(root); err != nil || command != filepath.Join(top, "node_modules", ".bin", "daive") {
		t.Fatalf("got %q, %v", command, err)
	}
}
