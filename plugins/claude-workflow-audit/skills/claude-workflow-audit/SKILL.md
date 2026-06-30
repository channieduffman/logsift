---
name: claude-workflow-audit
description: This skill should be used when the user asks to "audit my CLAUDE.md", "find inefficiencies in my workflow", "analyze my Claude Code sessions", "what should I add to CLAUDE.md", "why does Claude keep doing X", "review my session logs", or otherwise wants to improve a CLAUDE.md file or agent workflow based on what actually happened in past sessions. Uses the logsift CLI to mine local session logs for repeated user corrections, tool thrash, and redundant exploration, then proposes concrete CLAUDE.md edits for approval.
---

# Claude workflow audit

Mine local Claude Code session logs with `logsift` to find inefficiencies that a better
CLAUDE.md (or workflow change) would fix, then propose concrete edits. **Never write to
CLAUDE.md without showing the diff and getting approval first.**

## What this can and cannot see

logsift reads `~/.claude/projects/**/*.jsonl`. It exposes tool **names + counts**, message
**text**, **timestamps**, model, session metadata, **token usage** (`sessions list`/`show`), and a
**sliced view of tool inputs** — Bash commands and file paths via `sessions commands`. It does **not**
expose raw full tool inputs (file contents in Write/Edit) or dollar cost. So:

- The **most reliable** signal is still *repetition across sessions* of genuine user prompts —
  corrections, re-asked questions, the same instruction repeated. That is exactly what a CLAUDE.md
  rule eliminates.
- "Shell vs native" and "most-accessed files" are now **evidence-backed**, not name-level guesses:
  the digest reads actual Bash command text (real `cat`/`grep`/`find` counts) and real file-access
  counts. Recurring commands and token usage corroborate and prioritize.
- Token counts **quantify** cost (which inefficiency is most expensive) but don't diagnose *why* —
  pair them with the prompt/command/file signals, don't report them alone.
- Command↔error pairing (recurring failures) is **not yet available** — see heuristics #8.

Note: tool_results in Claude Code logs are stored as role=user, so plain `logsift sessions prompts`
mixes them in with human input. The helper script uses `logsift sessions prompts --genuine`, which
isolates human-typed prompts at the source — this requires a logsift build new enough to support the
`--genuine` flag (Phase 0 builds a fresh one if needed).

## Phase 0 — Resolve the logsift binary

Find logsift before doing anything else:

1. `command -v logsift` — if on PATH, use it.
2. Else, if a logsift repo checkout is present, build it: `go build -o logsift .` and use that path
   (pass it via `--logsift`). Note: a stale `logsift` may already be on PATH — prefer a freshly
   built binary when auditing in the logsift repo itself.
3. Else stop and tell the user how to get logsift (build from source or install).

logsift honors `CLAUDE_CONFIG_DIR`; no action needed beyond having it set in the environment.

## Phase 1 — Build the digest

Run the bundled helper (it orchestrates logsift and reduces logs to a compact digest):

```bash
python3 <skill-dir>/scripts/digest.py --path "<project-dir>" [--logsift <path>]
```

- Default scope is the **current project**. Pass `--path` to the project root (recommended even for
  cwd, for determinism).
- Add `--all` only if the user explicitly asks to analyze every project (slower, noisier).
- `--limit N` caps sessions per project (default 50); `--json` emits structured data if you need
  to post-process.

Read the digest's stdout. The key sections: **recurring user phrases**, **correction /
standing-instruction prompts**, **repeated path references**, **tool histogram / shell-vs-native**,
and the **per-session summary**.

## Phase 2 — Read the current CLAUDE.md

Read the project's `CLAUDE.md` (and the user-global `~/.claude/CLAUDE.md` if present) so findings
are checked against what is *already* documented. A "missing rule" that already exists verbatim is
not a finding — it means the rule is being ignored, which is a different (and worth-noting) problem.

## Phase 3 — Analyze

For each candidate signal in the digest, classify it against the taxonomy in
`references/heuristics.md`. For every finding, capture:

- **Evidence** — which sessions, how many times (quote the digest counts).
- **Inefficiency** — what wasted effort or repeated friction it caused.
- **Fix** — the specific CLAUDE.md addition/edit, or workflow change, that would prevent it.

Be skeptical. A single one-off correction is weak; something recurring across ≥2 sessions, or a
clear conversational correction ("don't run the build", "use X not Y"), is strong. Drop findings
that are just pasted code/docs the digest's filters let through. Prefer fewer, well-grounded
findings over a long speculative list.

## Phase 4 — Report and propose

Produce, in this order:

1. **Findings report** — ranked by frequency/impact. Each finding: evidence → inefficiency → fix.
2. **Proposed CLAUDE.md edits** — as a concrete diff or clearly-marked before/after block. Keep
   additions terse and imperative, matching the existing CLAUDE.md's voice. Do not duplicate rules
   already present.
3. **Limitations note** — restate that tool inputs/tokens/cost were not available, so shell/thrash
   conclusions are name-level hints.

Then **stop and ask for approval.** Only apply edits to CLAUDE.md after the user approves. When
applying, make minimal, surgical edits — do not reflow or restructure the file.

## Additional resources

- **`references/heuristics.md`** — the inefficiency taxonomy: each digest signal, how to interpret
  it, and the shape of the CLAUDE.md fix it implies.
- **`scripts/digest.py`** — the logsift-orchestration + digest builder. `--help` lists all flags.
