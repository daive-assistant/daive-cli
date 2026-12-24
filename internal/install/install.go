// Package install makes a new project (`daive new`): its folder, the plugins I pick, and what they
// need to work. It knows no plugin but by its manifest: what each one asks, and what the vault's
// bridges ask, comes from the packages it has just installed.
package install

import (
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/x/term"

	"github.com/daive-assistant/daive-cli/internal/project"
)

// The oldest Node that Daive runs on.
const nodeMajor, nodeMinor = 22, 18

const later = "later"
const typed = "typed"

// New makes a project in the folder args names, or in the one it asks for.
func New(args []string) error {
	if !term.IsTerminal(os.Stdin.Fd()) || !term.IsTerminal(os.Stdout.Fd()) {
		return errors.New("daive new asks questions: run it in a terminal")
	}
	if err := checkTools(); err != nil {
		return err
	}
	ask := terminal{}
	folder, err := folderOf(args, ask)
	if err != nil {
		return err
	}
	all := Plugins()
	width, _, err := term.GetSize(os.Stdout.Fd())
	if err != nil {
		return err
	}
	ids, err := ask.pick("Which plugins?", "Space picks one, Enter goes on. Change them later in daive.config.ts.", rowsOf(all, width))
	if err != nil {
		return err
	}
	plugins, added := withNeeds(all, ids)
	for _, plugin := range added {
		fmt.Printf("%s comes too: a plugin you picked needs it.\n", plugin.Name)
	}

	if err := writeProject(folder, plugins); err != nil {
		return err
	}
	if err := fetch(folder, plugins); err != nil {
		return fmt.Errorf("%w\n%s is written, but not installed: once this is fixed, delete it and run daive new again", err, folder)
	}
	command, err := project.Command(folder)
	if err != nil {
		return err
	}
	err = configure(folder, command, plugins, ask, os.Stdout)
	if err != nil && !errors.Is(err, errStopped) {
		return err
	}
	if err != nil {
		fmt.Println("\nStopped. What you did not answer is in Daive, under Settings.")
	}
	fmt.Printf("\n%s is ready. To run it:\n\n  cd %s\n  daive start\n\n", nameOf(folder), shellQuoted(folder))
	return nil
}

// rowsOf shows each plugin on one line of a terminal of this width.
func rowsOf(plugins []Plugin, width int) []choice {
	names := 0
	for _, plugin := range plugins {
		names = max(names, len(plugin.Name))
	}
	rows := make([]choice, len(plugins))
	for index, plugin := range plugins {
		// What the list draws around a row: its border, its cursor and its mark.
		row := []rune(fmt.Sprintf("%-*s  %s", names, plugin.Name, plugin.Description))
		if room := max(width-8, names); len(row) > room {
			row = append(row[:room-1], '…')
		}
		rows[index] = choice{plugin.ID, string(row)}
	}
	return rows
}

func shellQuoted(path string) string {
	if strings.ContainsAny(path, " \t'\"\\$&()*;<>?[]`|~#!{}") {
		return "'" + strings.ReplaceAll(path, "'", `'\''`) + "'"
	}
	return path
}

func checkTools() error {
	said, err := exec.Command("node", "--version").Output()
	if err != nil {
		return fmt.Errorf("daive runs on Node %d.%d or later, which is not installed: see https://nodejs.org", nodeMajor, nodeMinor)
	}
	var major, minor int
	version := strings.TrimSpace(string(said))
	if _, err := fmt.Sscanf(version, "v%d.%d", &major, &minor); err != nil {
		return fmt.Errorf("node --version says %q", version)
	}
	if major < nodeMajor || (major == nodeMajor && minor < nodeMinor) {
		return fmt.Errorf("daive runs on Node %d.%d or later, and this is %s", nodeMajor, nodeMinor, version)
	}
	for tool, where := range map[string]string{"pnpm": "https://pnpm.io/installation", "git": "https://git-scm.com"} {
		if _, err := exec.LookPath(tool); err != nil {
			return fmt.Errorf("daive new needs %s, which is not installed: see %s", tool, where)
		}
	}
	return nil
}

func folderOf(args []string, ask prompts) (string, error) {
	given := ""
	if len(args) > 0 {
		given = args[0]
	} else {
		typed, err := ask.line(line{
			title:   "Where does the project go?",
			help:    "A new folder, which holds what you write in Daive: keep it in git.",
			initial: "my-daive",
			valid: func(text string) error {
				folder, err := filepath.Abs(strings.TrimSpace(text))
				if err != nil {
					return err
				}
				return free(folder)
			},
		})
		if err != nil {
			return "", err
		}
		given = strings.TrimSpace(typed)
	}
	folder, err := filepath.Abs(given)
	if err != nil {
		return "", err
	}
	return folder, free(folder)
}

// fetch makes folder a repository and installs the plugins in it, saying what pnpm says.
func fetch(folder string, plugins []Plugin) error {
	packages := []string{"add", "@daive/core"}
	for _, plugin := range plugins {
		packages = append(packages, plugin.Package)
	}
	steps := [][]string{
		append([]string{"pnpm"}, packages...),
		{"pnpm", "add", "--save-dev", "@daive/sandbox"},
	}
	if !holdsGit(folder) {
		steps = append([][]string{{"git", "init", "--quiet"}}, steps...)
	}
	for _, step := range steps {
		running := exec.Command(step[0], step[1:]...)
		running.Dir, running.Stdout, running.Stderr = folder, os.Stdout, os.Stderr
		if err := running.Run(); err != nil {
			return fmt.Errorf("%s: %w", strings.Join(step, " "), err)
		}
	}
	return nil
}

func holdsGit(folder string) bool {
	_, err := os.Stat(filepath.Join(folder, ".git"))
	return err == nil
}

// secret is a question whose answer goes to the vault, and where that answer may be sent.
type secret struct {
	plugin pluginQuestions
	question
	to string
}

// configure asks what the installed plugins need: their settings go in the project's config, their
// secrets in its vault. Anything may be left for later.
func configure(folder, command string, plugins []Plugin, ask prompts, out io.Writer) error {
	asked, err := questionsOf(command, folder)
	if err != nil {
		fmt.Fprintf(out, "\nThis version of Daive cannot say what its plugins need: %v\nTheir settings are in Daive, under Settings.\n", err)
		return nil
	}
	fixed := options{}
	var secrets []secret
	for _, plugin := range asked {
		answers := map[string]string{}
		for _, one := range plugin.Questions {
			if one.Kind == "secret" {
				continue
			}
			answer, err := ask.line(line{
				title:       plugin.Name + ": " + one.Label,
				help:        one.Help + "\nEmpty: later, in Daive.",
				placeholder: one.Placeholder,
				valid:       validOf(one.Kind),
			})
			if err != nil {
				return err
			}
			if answer = strings.TrimSpace(answer); answer != "" {
				answers[one.Name] = answer
			}
		}
		if len(answers) > 0 {
			fixed[plugin.Plugin] = answers
		}
		for _, one := range plugin.Questions {
			to := one.To
			if to == "" {
				to = answers[one.ToAnswerOf]
			}
			// Without the address it may be sent to, a secret would be of no use yet.
			if one.Kind == "secret" && to != "" {
				secrets = append(secrets, secret{plugin, one, to})
			}
		}
	}
	if len(fixed) > 0 {
		if err := writeConfig(folder, plugins, fixed); err != nil {
			return err
		}
	}
	return fillVault(folder, command, secrets, ask, out)
}

func validOf(kind string) func(string) error {
	return func(text string) error {
		if text = strings.TrimSpace(text); text == "" || kind != "url" {
			return nil
		}
		address, err := url.Parse(text)
		if err != nil || address.Host == "" || (address.Scheme != "https" && address.Scheme != "http") {
			return errors.New("an address starts with https://")
		}
		return nil
	}
}
