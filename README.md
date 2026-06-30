# logsift

Read and parse Claude Code's local conversation logs from the terminal.

Claude Code stores every session as JSONL under `~/.claude/projects/**/*.jsonl`.
`logsift` reads those files and renders sessions, transcripts, prompts, search
results, and tool-usage stats — as aligned tables or JSON. No network calls;
everything is local.

A Go port of [martinalderson/claude-log-cli](https://github.com/martinalderson/claude-log-cli) (originally C#).

## Install

Requires Go 1.26+.

```bash
go build -o logsift .
```

Then put it on your `PATH` (e.g. `cp logsift ~/.local/bin/`), or run `./logsift`
directly from the project directory.

Static / distributable build:

```bash
CGO_ENABLED=0 go build -ldflags="-s -w -X main.Version=$(git describe --tags --always)" -trimpath -o logsift .
```

## Usage

```
logsift <command> [options]
```

By default `logsift` auto-detects the project from your current working
directory (walking up until it finds a matching `~/.claude/projects/` folder).
Use `--path` to target a different project.

### Commands

```
sessions list                 List all sessions for the current project
sessions show <id|#>          Show a session summary
sessions messages <id|#>      Show all messages in a session
sessions prompts <id|#>       Show only your prompts from a session
sessions search <query>       Search message text across all sessions
sessions tools [<id|#>]       Tool-usage stats (all sessions, or one)
projects list                 List all Claude Code projects
```

Bare `sessions` behaves like `sessions list`; bare `projects` like `projects list`.

A session is referenced by its **full UUID** or its **1-based index** from
`sessions list`.

### Options

```
--path <dir>            Project path (default: auto-detect from cwd)
--format <table|json>   Output format (default: table)
--debug                 Print malformed-line parse errors to stderr
--version               Print version
```

### Examples

```bash
logsift sessions list
logsift sessions list --path /Users/me/my-project
logsift sessions show 3
logsift sessions prompts 3
logsift sessions search "docker"
logsift sessions messages 1 --format json
logsift sessions tools
logsift projects list
```

## Notes & behavior

- **Project-folder naming.** Claude Code names its `~/.claude/projects/` subdirs
  by replacing every non-alphanumeric character in the absolute project path
  with `-` (so `/`, `.`, `_`, and spaces all become `-`). `logsift` matches this
  scheme exactly. The original C# tool only replaced path separators, so it
  failed to locate projects whose path contained a `.` (e.g. a username like
  `chandler.duffey`); this port fixes that.
- **Polymorphic content.** A message's `content` may be a plain string or an
  array of blocks; `logsift` handles both, and recurses into nested
  `tool_result` content when extracting text.
- **Malformed lines** are skipped silently; pass `--debug` to see them.
- **ANSI colors** are emitted raw, with no TTY check — consistent with the
  original. Pipe through a stripper or use `--format json` for clean,
  non-colorized output.
- **Timestamps** display in local time; file modification times display in UTC.

## Development

```bash
go build ./...     # compile
go vet ./...       # static checks
go test ./...      # unit tests
```

Layout:

```
main.go              entrypoint
cmd/                 cobra commands (sessions/projects + subcommands)
internal/parser/     JSONL I/O, session parsing, project-key derivation
internal/model/      data types
internal/output/     table + JSON renderers
```

## License

Same as the upstream project it ports.
