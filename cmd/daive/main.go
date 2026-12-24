// Daive's command, installed once on a machine: it makes a new project (`daive new`), and hands
// every other command to the one of the project it is run in, which knows how to run it.
package main

import (
	"errors"
	"fmt"
	"os"
	"runtime/debug"
	"strings"

	"github.com/daive-assistant/daive-cli/internal/install"
	"github.com/daive-assistant/daive-cli/internal/project"
)

const usage = `daive <command>

  new [folder]   a new project: its plugins, their settings and its vault, asked one by one
  dev            the project of this folder, its server started again as its sources change
  start          the project of this folder, its interface built once and served by its server

  --port <port>       dev and start: the port of the address I open (without it, a free one)
  --project <folder>  the project (without it, the nearest daive.config.ts from here up)
  --home <folder>     where Daive keeps its state (without it, DAIVE_HOME, else <project>/.daive)

Any other command (build, sandbox, happen) is the project's own too.
`

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		fmt.Print(usage)
		return nil
	}
	switch args[0] {
	case "help", "--help", "-h":
		fmt.Print(usage)
		return nil
	case "version", "--version":
		fmt.Println(version())
		return nil
	case "new":
		if len(args) > 2 || (len(args) == 2 && strings.HasPrefix(args[1], "-")) {
			return errors.New("daive new takes one folder, and asks the rest")
		}
		return install.New(args[1:])
	default:
		return project.Run(args)
	}
}

// The tag of the release this binary is from, written by scripts/build.sh.
var release string

func version() string {
	if release != "" {
		return release
	}
	if info, ok := debug.ReadBuildInfo(); ok {
		return info.Main.Version
	}
	return "unknown"
}
