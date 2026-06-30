#!/usr/bin/env python3
"""Build a compact digest of Claude Code session logs for workflow auditing.

Uses the `logsift` CLI for the session list (ordering/metadata), the tool
histogram, and the genuine-prompt corpus (`sessions prompts --genuine`, which
isolates human-typed prompts from tool_results, hook/meta entries, and
slash-command wrappers). Reduces it all to a summary the calling agent reasons
over (rather than dumping full transcripts). Requires a logsift build new enough
to support the --genuine flag.

Signals produced:
  - Tool histogram (aggregate) + a shell-vs-native indicator.
  - Per-session metadata one-liners (counts, tool uses, first genuine prompt).
  - Recurring user phrases across sessions (the strongest CLAUDE.md-gap signal).
  - Correction-marker prompts ("don't", "always", "use X not Y", ...).
  - Path-like references repeated across sessions (re-exploration proxy).

Hard limitation: logsift exposes tool NAMES + counts, message TEXT, timestamps,
and metadata -- NOT tool inputs/arguments, tokens, or cost. So shell-vs-native
and "thrash" are coarse, name-level signals. The reliable signal is repetition
of genuine user prompts across sessions.

stdlib only.
"""

import argparse
import json
import os
import re
import shutil
import subprocess
import sys
from collections import Counter, defaultdict

# --------------------------------------------------------------------------
# Prompt isolation
#
# Tool_results, slash-command bodies, and hook output are all stored with
# role == "user" in Claude Code's logs. Isolating genuinely human-typed prompts
# is delegated to `logsift sessions prompts --genuine`, which filters them at the
# source. The prose-level filters below operate on that already-clean output:
# they strip pasted markup/code *lines within* a genuine prompt so phrase and
# correction mining sees conversational text, not pasted blocks.
# --------------------------------------------------------------------------

# A line that looks like `   42\tsome code` -- i.e. pasted, line-numbered file content.
LINENUM_RE = re.compile(r"^\s*\d+\t")

# Correction / standing-instruction markers. A genuine prompt containing these is
# a strong candidate for a missing CLAUDE.md rule even if it appears only once.
CORRECTION_RE = re.compile(
    r"\b(don'?t|do not|stop|always|never|again|instead|prefer|"
    r"use .+ not |use .+ instead|i (?:told|asked|said)|please stop|"
    r"why (?:did|are) you|you (?:keep|always|never|should|must)|"
    r"remember to|make sure|no need to|quit)\b",
    re.IGNORECASE,
)

# Path-like token: has a slash and a filename-ish tail, or a known dotfile.
PATH_RE = re.compile(r"(?:[\w.\-]+/)+[\w.\-]+|\b\w[\w.\-]*\.(?:go|py|md|js|ts|json|ya?ml|sh|tsx|rs|java|rb)\b")

STOP_WORDS_LINE_MIN = 4   # ignore phrases shorter than this many words
STOP_WORDS_LINE_MAX = 30  # ignore phrases longer than this (pasted prose, not a rule)

# Shell utilities with first-class native-tool equivalents. Their presence in a
# Bash command is a real (not name-level) shell-vs-native signal: cat/head/tail →
# Read, grep → Grep, find → Glob, sed/awk → Edit.
NATIVE_EQUIV = {"cat", "grep", "egrep", "fgrep", "rg", "find", "sed", "awk", "head", "tail", "ls"}

# Tools whose salient input is a file path (for most-accessed-files aggregation).
FILE_TOOLS = {"Read", "Edit", "MultiEdit", "Write", "NotebookEdit"}


def normalize_bash(cmd: str) -> str:
    """Reduce a Bash command line to a coarse signature for recurrence counting:
    drop leading `cd …;`/`export …;` preamble, then keep the first two tokens."""
    s = cmd.strip()
    # Strip leading cd/export segments separated by ; or &&.
    parts = re.split(r"\s*(?:&&|;)\s*", s)
    while len(parts) > 1 and re.match(r"^(cd|export|PATH=|source|\.)\b", parts[0]):
        parts = parts[1:]
    head = parts[0].strip() if parts else s
    toks = head.split()
    return " ".join(toks[:2]) if toks else head


def shell_uses_native_equiv(cmd: str) -> list[str]:
    """Return the native-equivalent utilities invoked in a Bash command line."""
    toks = re.findall(r"[A-Za-z_][\w.-]*", cmd)
    return sorted({t for t in toks if t in NATIVE_EQUIV})


# Lines that are pasted markup/code rather than typed prose. Genuine corrections
# and recurring instructions are conversational, so these are skipped when mining
# phrases and correction markers (a single prompt often contains large pasted blocks).
MARKUP_PREFIX_RE = re.compile(r"^\s*(?:[-*>#|]|\d+[.)]|```|//|#)")


# Code/command/JSON syntax that marks a line as pasted rather than typed prose.
CODE_SYNTAX_RE = re.compile(r"--\w|\":|[{}();]|=\S|\w+\(")


def looks_like_markup(line: str) -> bool:
    s = line.strip()
    if not s:
        return True
    if LINENUM_RE.match(line):  # pasted, line-numbered file content
        return True
    if MARKUP_PREFIX_RE.match(line):
        return True
    if "`" in s or "&gt;" in s or "&lt;" in s or "&amp;" in s:
        return True
    if CODE_SYNTAX_RE.search(s):
        return True
    return False


def normalize_phrase(line: str) -> str:
    """Lowercase, collapse whitespace, strip surrounding punctuation."""
    s = re.sub(r"\s+", " ", line.strip().lower())
    s = s.strip(" \t\r\n.,;:!?-*#>`\"'()[]")
    return s


# --------------------------------------------------------------------------
# logsift invocation
# --------------------------------------------------------------------------


def resolve_logsift(explicit: str | None) -> str:
    # An explicit --logsift or $LOGSIFT is authoritative: if it doesn't resolve,
    # fail loudly rather than silently falling back to a (possibly stale) PATH binary.
    for cand, label in ((explicit, "--logsift"), (os.environ.get("LOGSIFT"), "$LOGSIFT")):
        if cand:
            if os.path.exists(cand):
                return cand
            if w := shutil.which(cand):
                return w
            sys.exit(f"error: {label} path not found: {cand}")
    found = shutil.which("logsift")
    if found:
        return found
    sys.exit(
        "error: `logsift` not found. Build it (go build -o logsift .) and put it on "
        "PATH, set $LOGSIFT, or pass --logsift <path>."
    )


def run_logsift(binary: str, args: list[str]) -> str:
    try:
        out = subprocess.run(
            [binary, *args], capture_output=True, text=True, check=True
        )
        return out.stdout
    except subprocess.CalledProcessError as e:
        sys.stderr.write(f"logsift {' '.join(args)} failed: {e.stderr.strip()}\n")
        return ""
    except (FileNotFoundError, PermissionError, OSError) as e:
        sys.exit(f"error: could not run logsift binary '{binary}': {e}")


def logsift_json(binary: str, args: list[str]):
    raw = run_logsift(binary, [*args, "--format", "json"])
    if not raw.strip():
        return []
    try:
        return json.loads(raw)
    except json.JSONDecodeError as e:
        sys.stderr.write(f"could not parse logsift JSON for {args}: {e}\n")
        return []


def projects_root() -> str:
    cfg = os.environ.get("CLAUDE_CONFIG_DIR") or os.path.join(
        os.path.expanduser("~"), ".claude"
    )
    return os.path.join(cfg, "projects")


def genuine_prompts(binary: str, idx: int, path: str | None) -> list[str]:
    """Human-typed prompts for session `idx`, via `logsift prompts --genuine`.

    logsift isolates genuine prompts at the source (dropping tool_results,
    hook/meta entries, and slash-command wrappers), so no raw-JSONL parsing is
    needed here. Requires a logsift build new enough to support --genuine.
    """
    args = ["sessions", "prompts", str(idx), "--genuine"]
    if path:
        args += ["--path", path]
    return [
        m.get("content", "")
        for m in logsift_json(binary, args)
        if m.get("content", "").strip()
    ]


def discover_project_paths(binary: str) -> list[str]:
    """For --all: find every project's real cwd path from its session files."""
    root = projects_root()
    paths: set[str] = set()
    if not os.path.isdir(root):
        return []
    for sub in sorted(os.listdir(root)):
        d = os.path.join(root, sub)
        if not os.path.isdir(d):
            continue
        jsonls = [f for f in os.listdir(d) if f.endswith(".jsonl")]
        if not jsonls:
            continue
        newest = max(jsonls, key=lambda f: os.path.getmtime(os.path.join(d, f)))
        # Read the first parseable line to recover the real `cwd`.
        try:
            with open(os.path.join(d, newest), encoding="utf-8") as fh:
                for line in fh:
                    try:
                        obj = json.loads(line)
                    except json.JSONDecodeError:
                        continue
                    cwd = obj.get("cwd")
                    if cwd:
                        paths.add(cwd)
                        break
        except OSError:
            continue
    return sorted(paths)


# --------------------------------------------------------------------------
# Per-project analysis
# --------------------------------------------------------------------------


def analyze_project(binary: str, path: str | None, limit: int) -> dict | None:
    base = ["sessions", "list"]
    if path:
        base += ["--path", path]
    sessions = logsift_json(binary, base)
    if not sessions:
        return None
    sessions = sessions[:limit]

    list_args_path = ["--path", path] if path else []
    tool_hist = logsift_json(binary, ["sessions", "tools", *list_args_path])
    # Sliced tool inputs (Bash commands, file paths). Empty list if the logsift
    # build predates `sessions commands` -- the related sections then stay empty.
    cmd_stats = logsift_json(binary, ["sessions", "commands", "--top", "0", *list_args_path])

    # phrase -> set of session indices it appeared in; and total occurrences
    phrase_sessions: dict[str, set[int]] = defaultdict(set)
    phrase_count: Counter = Counter()
    correction_hits: list[dict] = []
    path_sessions: dict[str, set[int]] = defaultdict(set)
    session_rows: list[dict] = []

    for idx, s in enumerate(sessions, start=1):
        genuine = genuine_prompts(binary, idx, path)
        first_genuine = next((g.strip().replace("\n", " ") for g in genuine), "")

        for g in genuine:
            for line in g.splitlines():
                if looks_like_markup(line):
                    continue
                norm = normalize_phrase(line)
                wc = len(norm.split())
                if STOP_WORDS_LINE_MIN <= wc <= STOP_WORDS_LINE_MAX:
                    phrase_sessions[norm].add(idx)
                    phrase_count[norm] += 1
                # Correction markers (record the raw line, capped length).
                if CORRECTION_RE.search(line) and 3 <= wc <= 40:
                    correction_hits.append(
                        {"session": idx, "text": line.strip()[:200]}
                    )
            for m in PATH_RE.findall(g):
                if "/" in m or "." in m:
                    path_sessions[m].add(idx)

        session_rows.append(
            {
                "index": idx,
                "branch": s.get("gitBranch") or "-",
                "created": (s.get("created") or "")[:10],
                "userMsgs": s.get("userMessageCount"),
                "assistantMsgs": s.get("assistantMessageCount"),
                "toolUses": s.get("toolUseCount"),
                "sizeBytes": s.get("fileSizeBytes"),
                "inputTokens": s.get("inputTokens", 0),
                "outputTokens": s.get("outputTokens", 0),
                "cacheReadTokens": s.get("cacheReadInputTokens", 0),
                "firstPrompt": first_genuine[:120],
                "genuinePromptCount": len(genuine),
            }
        )

    # Recurring phrases: appear in >= 2 distinct sessions.
    recurring = sorted(
        (
            {"phrase": p, "sessions": len(sess), "occurrences": phrase_count[p]}
            for p, sess in phrase_sessions.items()
            if len(sess) >= 2
        ),
        key=lambda r: (r["sessions"], r["occurrences"]),
        reverse=True,
    )[:25]

    # Repeated path references across >= 2 sessions.
    repeated_paths = sorted(
        (
            {"path": p, "sessions": len(sess)}
            for p, sess in path_sessions.items()
            if len(sess) >= 2
        ),
        key=lambda r: r["sessions"],
        reverse=True,
    )[:20]

    # Dedup correction hits by normalized text; keep highest-frequency.
    corr_norm: Counter = Counter()
    corr_example: dict[str, str] = {}
    corr_sessions: dict[str, set[int]] = defaultdict(set)
    for h in correction_hits:
        n = normalize_phrase(h["text"])
        corr_norm[n] += 1
        corr_sessions[n].add(h["session"])
        corr_example.setdefault(n, h["text"])
    corrections = sorted(
        (
            {
                "text": corr_example[n],
                "count": corr_norm[n],
                "sessions": len(corr_sessions[n]),
            }
            for n in corr_norm
        ),
        key=lambda r: (r["sessions"], r["count"]),
        reverse=True,
    )[:25]

    # --- Command-level signals from sliced tool inputs ---
    top_commands: Counter = Counter()         # normalized Bash signature -> count
    cmd_example: dict[str, str] = {}          # signature -> a representative raw command
    file_access: Counter = Counter()          # file path -> total access count
    native_equiv: Counter = Counter()         # native-equivalent utility -> Bash invocations
    native_examples: dict[str, str] = {}
    for c in cmd_stats:
        tool, inp, n = c.get("tool"), c.get("input", ""), c.get("count", 0)
        if tool == "Bash":
            sig = normalize_bash(inp)
            top_commands[sig] += n
            cmd_example.setdefault(sig, inp.strip())
            for util in shell_uses_native_equiv(inp):
                native_equiv[util] += n
                native_examples.setdefault(util, inp.strip())
        elif tool in FILE_TOOLS:
            file_access[inp] += n

    top_commands_list = [
        {"command": cmd_example[sig], "signature": sig, "count": n}
        for sig, n in top_commands.most_common(15)
    ]
    most_accessed = [
        {"path": p, "accesses": n} for p, n in file_access.most_common(15) if n >= 2
    ]
    native_equiv_list = [
        {"util": u, "bashInvocations": n, "example": native_examples[u][:100]}
        for u, n in native_equiv.most_common()
    ]

    # --- Token usage ---
    tot_in = sum(r["inputTokens"] for r in session_rows)
    tot_out = sum(r["outputTokens"] for r in session_rows)
    tot_cache = sum(r["cacheReadTokens"] for r in session_rows)
    tot_genuine = sum(r["genuinePromptCount"] for r in session_rows) or 1
    tokens = {
        "totalInput": tot_in,
        "totalOutput": tot_out,
        "totalCacheRead": tot_cache,
        "outputPerGenuinePrompt": round(tot_out / tot_genuine),
    }

    counts = {t["name"]: t["count"] for t in tool_hist}
    return {
        "projectPath": path or "(cwd auto-detect)",
        "sessionCount": len(sessions),
        "toolHistogram": tool_hist,
        "commandsAvailable": bool(cmd_stats),
        "shellVsNative": {"bash": counts.get("Bash", 0), "nativeEquivUtils": native_equiv_list},
        "topCommands": top_commands_list,
        "mostAccessedFiles": most_accessed,
        "tokens": tokens,
        "sessions": session_rows,
        "recurringPhrases": recurring,
        "correctionPrompts": corrections,
        "repeatedPathReferences": repeated_paths,
    }


# --------------------------------------------------------------------------
# Rendering
# --------------------------------------------------------------------------


def render_markdown(reports: list[dict]) -> str:
    out: list[str] = ["# Claude Code workflow audit digest\n"]
    out.append(
        "> Source: `logsift`, including token usage and sliced tool inputs "
        "(Bash commands + file paths). Raw full inputs and dollar cost are not "
        "available. The most reliable signal remains repetition across sessions — "
        "now corroborated by command/file-access data.\n"
    )
    for r in reports:
        out.append(f"\n## Project: `{r['projectPath']}`  ({r['sessionCount']} sessions)\n")

        out.append(
            "**Tool histogram (aggregate):** "
            + ", ".join(f"{t['name']}={t['count']}" for t in r["toolHistogram"])
        )

        tk = r["tokens"]
        out.append(
            f"\n**Token usage:** {tk['totalInput']:,} in, {tk['totalOutput']:,} out, "
            f"{tk['totalCacheRead']:,} cache-read; ~{tk['outputPerGenuinePrompt']:,} "
            f"output tokens per genuine prompt."
        )

        sv = r["shellVsNative"]
        if not r["commandsAvailable"]:
            out.append("\n**Command data:** unavailable (logsift build predates `sessions commands`).")
        elif sv["nativeEquivUtils"]:
            out.append(
                "\n**Shell-over-native (real, from Bash command text):** "
                + ", ".join(f"{u['util']}×{u['bashInvocations']}" for u in sv["nativeEquivUtils"])
                + " — candidates for native Read/Grep/Glob/Edit."
            )
        else:
            out.append("\n**Shell-over-native:** none detected in Bash command text.")

        if r["topCommands"]:
            out.append("\n\n### Top commands (normalized Bash signatures)\n")
            for c in r["topCommands"]:
                ex = c["command"].replace("\n", " ")[:90]
                out.append(f"- _{c['count']}×_ `{c['signature']}` — e.g. `{ex}`")

        if r["mostAccessedFiles"]:
            out.append("\n\n### Most-accessed files (Read/Edit/Write, ≥2×)\n")
            for f in r["mostAccessedFiles"]:
                out.append(f"- _{f['accesses']}×_: `{f['path']}`")

        out.append("")
        if r["recurringPhrases"]:
            out.append("\n### Recurring user phrases (≥2 sessions) — top CLAUDE.md-gap signal\n")
            for p in r["recurringPhrases"]:
                out.append(
                    f"- _{p['sessions']} sessions, {p['occurrences']}×_: {p['phrase']}"
                )
        else:
            out.append("\n### Recurring user phrases\n_(none across ≥2 sessions)_")

        if r["correctionPrompts"]:
            out.append("\n\n### Correction / standing-instruction prompts\n")
            for c in r["correctionPrompts"]:
                out.append(
                    f"- _{c['sessions']} sess, {c['count']}×_: {c['text']}"
                )

        if r["repeatedPathReferences"]:
            out.append("\n\n### Paths referenced across ≥2 sessions (re-exploration proxy)\n")
            for p in r["repeatedPathReferences"]:
                out.append(f"- _{p['sessions']} sessions_: `{p['path']}`")

        out.append("\n\n### Per-session summary\n")
        out.append("| # | created | branch | toolUses | genuine | out-tok | first prompt |")
        out.append("|--:|---------|--------|---------:|--------:|--------:|--------------|")
        for s in r["sessions"]:
            fp = (s["firstPrompt"] or "").replace("|", "\\|")
            out.append(
                f"| {s['index']} | {s['created']} | {s['branch']} | {s['toolUses']} | "
                f"{s['genuinePromptCount']} | {s['outputTokens']:,} | {fp} |"
            )
    return "\n".join(out)


def main() -> None:
    ap = argparse.ArgumentParser(description="Build a logsift-based workflow-audit digest.")
    ap.add_argument("--path", help="Project path to analyze (default: cwd auto-detect).")
    ap.add_argument("--all", action="store_true", help="Analyze every project in ~/.claude/projects.")
    ap.add_argument("--limit", type=int, default=50, help="Max sessions per project (default 50).")
    ap.add_argument("--logsift", help="Path to the logsift binary.")
    ap.add_argument("--json", action="store_true", help="Emit raw JSON digest instead of markdown.")
    args = ap.parse_args()

    binary = resolve_logsift(args.logsift)

    if args.all:
        paths = discover_project_paths(binary)
        if not paths:
            sys.exit("error: no projects found under the Claude config projects dir.")
        reports = [r for p in paths if (r := analyze_project(binary, p, args.limit))]
    else:
        r = analyze_project(binary, args.path, args.limit)
        reports = [r] if r else []

    if not reports:
        sys.exit(
            "No sessions found for this project. "
            "Check the path, or run with --all to scan every project."
        )

    if args.json:
        print(json.dumps(reports, indent=2))
    else:
        print(render_markdown(reports))


if __name__ == "__main__":
    main()
