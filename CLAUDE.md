# claude-log-cli

Go port of [martinalderson/claude-log-cli](https://github.com/martinalderson/claude-log-cli). Reads and parses Claude Code's local JSONL conversation logs (`~/.claude/projects/**/*.jsonl`). No network calls. Designed for agent consumption.

## Source Module

github.com/martinalderson/claude-log-cli

## General Instructions

- Prefer native Read/Grep/Glob tools to find, grep, awk, sed, etc. 
- Bubble assumptions to the user and ask for clarification.
- Ground all statements in facts rooted in documentation. 


## Structure

Binary name: `logsift`. Command surface mirrors the original C#: `sessions
list|show|messages|prompts|search|tools` and `projects list` (bare `sessions` /
`projects` behave like their `list` subcommand).

```
main.go                        # thin entrypoint; sets Version, calls cmd.Execute
cmd/
  root.go                      # root cmd, sessions/projects parents, persistent flags, session-id resolution
  list.go                      # sessions list
  show.go                      # sessions show (summary)
  messages.go                  # sessions messages (all messages)
  prompts.go                   # sessions prompts (user prompts only)
  search.go                    # sessions search (across sessions)
  stats.go                     # sessions tools (tool usage stats)
  projects.go                  # projects list
internal/
  parser/parser.go             # JSONL file I/O, session parsing, search, project-key derivation
  model/session.go             # SessionSummary, SessionMessage, ToolUse, raw JSONL types
  output/formatter.go          # Formatter interface + factory
  output/table.go              # ANSI table renderer
  output/json.go               # JSON renderer
```

## Behavioral notes

- **Project-key derivation** (`parser.GetProjectKey`): Claude Code names
  `~/.claude/projects/` subdirs by replacing every non-alphanumeric char in the
  absolute path with `-` (so `/`, `.`, `_`, spaces all become `-`). The original
  C# only replaced `/` and `\`, so it fails to locate projects whose path
  contains a `.` (e.g. the username `chandler.duffey`). The Go port matches
  Claude Code's actual scheme. See SPEC.md Gotcha 5.
- **Text extraction** (`parser.extractText`): recurses into `tool_result` nested
  content (SPEC Gap 1); text blocks joined with `\n`.
- **Session resolution**: full UUID or 1-based index only — no UUID-prefix
  lookup (SPEC Gap 2).
- **ANSI**: raw escapes, no isatty gating (SPEC Gap 4).

## Dependencies

- `github.com/spf13/cobra` — CLI framework
- stdlib only otherwise (`encoding/json`, `path/filepath`, `os`, `fmt`, `strings`)

## Build

**Prerequisite:** the Go toolchain is not on `PATH` on this machine — it lives at
`/usr/local/go/bin`. Prepend it before building: `export PATH="$PATH:/usr/local/go/bin"`.

```bash
# Dev
go build ./...

# Distribution
CGO_ENABLED=0 go build -ldflags="-s -w -X main.Version=${VERSION}" -trimpath -o logsift .

# Cross-compile
CGO_ENABLED=0 GOOS=darwin  GOARCH=arm64 go build -ldflags="-s -w" -trimpath -o logsift-darwin-arm64 .
CGO_ENABLED=0 GOOS=linux   GOARCH=amd64 go build -ldflags="-s -w" -trimpath -o logsift-linux-amd64 .
```
