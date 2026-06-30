# Porting claude-log-cli to Go — Key Points & Gotchas

## Context

Evaluating what a Go port of [martinalderson/claude-log-cli](https://github.com/martinalderson/claude-log-cli) would actually involve. The original is ~930 LOC of C# 13 / .NET 10, AOT-compiled, zero external deps. Goal is to understand the friction points before committing to the work.

---

## Decision Points (resolve these first)

### 1. External dependencies? ✅ Decided: cobra

Use `cobra` for CLI parsing. The original's hand-rolled `ParseOptions()` is self-described as fragile in the source comments. Cobra fixes the flag-ordering bug (`search "query" --format json` silently breaks with stdlib flag), collapses ~200 LOC of manual dispatch to ~50 LOC of command declarations, and is the community standard (kubectl, docker, helm). Binary size increase (~300–500KB) is noise against Go's 6–10MB runtime.

### 2. Error handling philosophy ✅ Decided: silent skip + --debug flag

Default behavior matches the original (skip bad lines). `--debug` surfaces parse errors to stderr. ~5 LOC cost, zero runtime overhead unless the flag is set.

```go
if err := json.Unmarshal([]byte(line), &entry); err != nil {
    if debugMode {
        fmt.Fprintf(os.Stderr, "warn: skipping malformed line: %v\n", err)
    }
    continue
}
```

### 3. ANSI color output ✅ Decided: raw ANSI escapes

Keep raw ANSI (`\x1b[36m` etc.). Zero dep, identical behavior to original, macOS/Linux target. Same Windows caveat as original — acceptable for a dev tool.

---

## Gotchas Grounded in Go Docs

### Gotcha 1: Polymorphic `content` field (highest risk)

**The problem:** `content` in each JSONL message is either a plain `string` or `[]ContentBlock`. Go structs can't express this natively.

**Documented solution:** `json.RawMessage` + custom `UnmarshalJSON`.

```go
type JsonlMessage struct {
    Role    string          `json:"role"`
    Content json.RawMessage `json:"content"` // defer parsing
}

// Post-process:
func (m *JsonlMessage) ParseContent() (string, []ContentBlock, error) {
    // Try string first
    var s string
    if err := json.Unmarshal(m.Content, &s); err == nil {
        return s, nil, nil
    }
    // Try array
    var blocks []ContentBlock
    if err := json.Unmarshal(m.Content, &blocks); err == nil {
        return "", blocks, nil
    }
    return "", nil, fmt.Errorf("content is neither string nor array")
}
```

**Gotcha within the gotcha:** `json.Unmarshal` on a type mismatch returns `UnmarshalTypeError` but *continues* — fields keep zero values. So if you try to unmarshal an array into a `string`, you get an error AND a zero-value string. Make sure to check `err != nil` explicitly, not inspect the string value.

**Documented behavior (from pkg.go.dev/encoding/json):** "To unmarshal JSON into a value implementing the Unmarshaler interface, Unmarshal calls that value's UnmarshalJSON method, including when the input is a JSON null." — this means your custom unmarshaler will be called even for null content; guard accordingly.

### Gotcha 2: stdlib `flag` ordering breaks the search command

**Documented behavior (pkg.go.dev/flag):** "Flag parsing stops just before the first non-flag argument."

The original supports: `claude-log search "my query" --format json`

With stdlib `flag`, `--format` after `"my query"` is parsed as a positional arg, not a flag. This silently ignores `--format`.

**Fix:** Use `cobra`, or use a `FlagSet` per subcommand and pass `os.Args[2:]` to it (the subcommand args, not the top-level args). The FlagSet approach is documented but manual.

### Gotcha 3: No source-gen ceremony needed (upside)

The original requires `[JsonSerializable]` attributes registered in `ClaudeLogJsonContext` for every model type — easy to forget when adding fields. Go's `encoding/json` uses reflection by default. No registration. Just add `json:"field_name"` struct tags.

Downside: the binary carries the full reflection machinery. For a dev tool this doesn't matter.

### Gotcha 4: Cross-compilation and binary size

**Documented build command (go help build):**
```bash
CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build \
  -ldflags="-s -w -X main.Version=${VERSION}" \
  -trimpath \
  -o claude-log-darwin-arm64 .
```

- `CGO_ENABLED=0` — pure Go binary, no C deps, required for cross-compilation without a cross-compiler
- `-s -w` — strip symbol table and DWARF debug info (~30% size reduction)
- `-trimpath` — removes host filesystem paths from the binary (reproducible builds, no path leakage)
- `-X main.Version=...` — embed version at build time (replaces the C# assembly version)

**Size expectation:** ~8–15MB stripped (vs C# AOT ~2–5MB). Go binaries include the runtime and GC. Not a problem for a dev tool.

**GitHub Actions matrix** maps directly:
```yaml
matrix:
  include:
    - goos: darwin,  goarch: arm64   # macOS ARM64
    - goos: linux,   goarch: amd64   # Linux x64
```

No `.NET 10 preview` pin needed — Go GA releases are stable.

### Gotcha 5: Project directory matching

`SessionParser` walks up from CWD and derives a key from the full path to match Claude's project folder naming scheme (how Claude names its `~/.claude/projects/` subdirs). This is path manipulation that needs to work on both macOS and Linux.

Go's `path/filepath` package handles OS-specific separators correctly. Use `filepath.Join`, `filepath.Abs`, `filepath.Dir` — never `strings.Split` on `/`. The original's behavior should map 1:1.

### Gotcha 6: `InvariantGlobalization` equivalent

The original sets `InvariantGlobalization=true` — timestamps display consistently regardless of system locale. In Go, `time.Format` uses a fixed reference time (`Mon Jan 2 15:04:05 MST 2006`) and is locale-independent by default. This behavior comes for free; no equivalent flag needed.

---

## Architecture Map (C# → Go)

| C# | Go equivalent |
|---|---|
| `Program.cs` + `CommandOptions` | `main.go` + cobra root command |
| `CommandRouter.cs` | cobra subcommand handlers (list, show, search, stats) |
| `SessionParser.cs` | `internal/parser/parser.go` |
| `Models/Session.cs` | `internal/model/session.go` |
| `Output/TableFormatter.cs` | `internal/output/table.go` |
| `Output/JsonFormatter.cs` | `internal/output/json.go` |
| `Output/IOutputFormatter.cs` | `internal/output/formatter.go` (interface) |
| `ClaudeLogJsonContext` (source-gen) | Not needed — stdlib reflection handles it |

---

## Verification Plan

1. `go build ./...` — clean compile
2. `CGO_ENABLED=0 go build -ldflags="-s -w" -trimpath -o claude-log .` — static binary
3. Run against actual `~/.claude/projects/` — confirm session listing, show, search, stats all produce identical output to the original
4. Test the `content` polymorphism edge: find a session with tool_use messages (array content) and one with plain text (string content) — verify both parse correctly
5. `go vet ./...` — catches common mistakes
6. Cross-compile: `GOOS=linux GOARCH=amd64 go build ...` — confirm no CGO leakage

---

## Gaps Found in Adversarial Review

### Gap 1: Nested content polymorphism in tool_result blocks ✅ Decided: recursive extractText helper

`tool_result` ContentBlocks can contain a nested `content` field that is itself `string | ContentBlock[]`. Key insight: `tool_use` blocks (what stats counts) only appear at the top level of a message — never nested inside `tool_result`. So tool counting doesn't need recursion. Only text extraction does.

**Solution:** Keep `ContentBlock` flat with `Content json.RawMessage`. Write a single recursive `extractText` helper (~20 LOC, no additional types):

```go
type ContentBlock struct {
    Type    string          `json:"type"`
    Text    string          `json:"text,omitempty"`
    Content json.RawMessage `json:"content,omitempty"` // tool_result nested content
}

func extractText(raw json.RawMessage) string {
    var s string
    if err := json.Unmarshal(raw, &s); err == nil {
        return s
    }
    var blocks []ContentBlock
    if err := json.Unmarshal(raw, &blocks); err == nil {
        var parts []string
        for _, b := range blocks {
            if b.Text != "" {
                parts = append(parts, b.Text)
            }
            if b.Content != nil {
                parts = append(parts, extractText(b.Content))
            }
        }
        return strings.Join(parts, " ")
    }
    return ""
}
```

### Gap 2: UUID prefix lookup ✅ Decided: drop it

The CLI is designed for agent use — agents always have the full UUID from a prior `list` call. Prefix shorthand is a human convenience that adds a collision edge case and a third lookup path. Port supports two session ID forms only: full UUID and `#N` index. Simplifies `CommandRouter` session resolution from three paths to two.

### Gap 3: Verification plan is not operationalized (MEDIUM RISK)

"Confirm identical output" requires a reference. If the C# binary is not available on the test machine, step 3 is an eyeball check that will miss subtle regressions (column widths, sort order, timestamp format).

**Fix:** Capture a reference output corpus from the C# binary before decommissioning it. Store as fixtures. Use `go test` golden file pattern: `testdata/list.golden`, `testdata/show-<id>.golden`, etc.

### Gap 4: ANSI gating on TTY (LOW RISK, unspecified)

Raw ANSI with no `isatty` check means escape codes appear in piped output, redirected files, and CI logs. The original has the same behavior — but it's not stated whether the port preserves this intentionally.

**Recommended:** Match original behavior (no isatty check) but document it. If isatty detection is wanted later, `golang.org/x/term` provides `term.IsTerminal(int(os.Stdout.Fd()))` without a third-party dep.

### Gap 5: go.mod module path unspecified (LOW RISK, mechanical)

`internal/` package imports break if the module path in `go.mod` is wrong. Must be specified before writing any import statements.

**Recommended path:** `github.com/martinalderson/claude-log-cli` (matches origin repo).

## Summary

All decisions resolved. Pre-implementation checklist:
- [ ] Capture golden output corpus from C# binary before decommissioning (`testdata/*.golden`)
- [ ] Set `go.mod` module path to `github.com/martinalderson/claude-log-cli`
