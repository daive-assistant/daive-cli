// Package project finds the project a command is run in, and the `daive` command it installed.
package project

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// ConfigFile makes a folder a project.
const ConfigFile = "daive.config.ts"

// Run becomes the project's own command with args: its signals, its terminal and its exit code are
// that command's, not a copy. It returns only when it could not.
func Run(args []string) error {
	from, err := os.Getwd()
	if err != nil {
		return err
	}
	root, err := Root(named(args), from)
	if err != nil {
		return err
	}
	command, err := Command(root)
	if err != nil {
		return err
	}
	return syscall.Exec(command, append([]string{command}, args...), os.Environ())
}

// named is the folder args name with --project, the last one said, as the project's command reads it.
func named(args []string) string {
	folder := ""
	for index, arg := range args {
		if value, ok := strings.CutPrefix(arg, "--project="); ok {
			folder = value
		} else if arg == "--project" && index+1 < len(args) {
			folder = args[index+1]
		}
	}
	return folder
}

// Root is the project's folder: the one given, else the nearest from `from` up that holds a config.
func Root(given, from string) (string, error) {
	if given != "" {
		if filepath.IsAbs(given) {
			return filepath.Clean(given), nil
		}
		return filepath.Join(from, given), nil
	}
	for folder := from; ; folder = filepath.Dir(folder) {
		if exists(filepath.Join(folder, ConfigFile)) {
			return folder, nil
		}
		if filepath.Dir(folder) == folder {
			return "", fmt.Errorf("no %s from %s up: run daive in a project, name one (--project), or make one (daive new)", ConfigFile, from)
		}
	}
}

// Command is the `daive` the project at root installed, in the nearest node_modules from there up.
func Command(root string) (string, error) {
	for folder := root; ; folder = filepath.Dir(folder) {
		if file := filepath.Join(folder, "node_modules", ".bin", "daive"); exists(file) {
			return file, nil
		}
		if filepath.Dir(folder) == folder {
			return "", fmt.Errorf("%s has no daive installed: run pnpm install there", root)
		}
	}
}

func exists(file string) bool {
	_, err := os.Stat(file)
	return !errors.Is(err, fs.ErrNotExist)
}
