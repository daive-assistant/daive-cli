# daive

The command of [Daive](https://github.com/daive-assistant/daive), a local web app around Claude Code built from plugins. Installed once on a machine, it makes a new project step by step, and runs the project of the folder I am in.

## Install

It needs Go 1.24 or later to be built, then Node 22.18 or later, pnpm and git to make a project. macOS and Linux only.

```bash
git clone https://github.com/daive-assistant/daive-cli.git
```

```bash
cd daive-cli && go install ./cmd/daive
```

`daive` is then in `$(go env GOPATH)/bin`, which must be on the `PATH`.

## Use

```bash
daive new my-project
```

asks which plugins the project lists, writes it, installs it with pnpm, then asks what those plugins cannot work without: an address (GitLab's) goes in `daive.config.ts`; a secret (Linear's API key) goes in the project's vault, typed or read through a bridge (Infisical). Anything can be left for later: it is in Daive's settings.

```bash
daive start --port 6500
```

runs the project of the current folder, its interface built once. `daive dev` follows its sources as they change. `--project` names another project, `--home` another place for its state. `daive build`, `daive sandbox` and `daive happen` work too.

## How it works

- `internal/project`: every command but `new` becomes the `daive` the project installed (`node_modules/.bin/daive`), by `exec`. An option of `dev` or `start` is therefore written in `@daive/core`, not here.
- `internal/install`: `daive new`. It names no plugin in its code. Those it offers are `plugins.json`; what it asks comes from the packages it has just installed, through two commands of `@daive/core`:
  - `daive setup questions` gives, as JSON, the required settings that have no default;
  - `daive setup secrets` is a keeper that makes the new vault. It says what the bridges ask, then does one gesture per line of its standard input. A secret is never an argument, an environment variable nor a file.

`plugins.json` is written from the manifests of a checkout of Daive, when a plugin is published or changes its words:

```bash
DAIVE_REPO=../daive go test ./internal/install -update
```

## Check a change

```bash
gofmt -l . && go vet ./... && DAIVE_REPO=../daive go test ./...
```
