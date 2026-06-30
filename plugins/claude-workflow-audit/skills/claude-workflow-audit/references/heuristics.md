# Inefficiency taxonomy

How to read each digest signal and the CLAUDE.md (or workflow) fix it implies. Every entry maps:
**signal in the digest → interpretation → proposed fix**. Confidence ratings reflect how reliably
the signal indicates a real, fixable inefficiency given logsift's limits (no tool inputs/tokens/cost).

## 1. Recurring user phrases (≥2 sessions) — HIGH confidence

**Signal:** The same normalized line of genuine user input appears across two or more sessions.

**Interpretation:** The user keeps typing the same thing. If it's an instruction or preference,
the agent isn't carrying it between sessions — that's precisely what CLAUDE.md is for. If it's a
question ("how do I run the tests?"), the answer isn't documented.

**Fix:** Add the instruction as an explicit rule, or document the answer (build/test/run command,
file location). Phrase imperatively and put it where the agent will see it.

## 2. Correction / standing-instruction prompts — HIGH confidence (when conversational)

**Signal:** Genuine prompts containing markers like *don't, stop, always, never, again, instead,
use X not Y, I told you, why did you, you keep, make sure, no need to*.

**Interpretation:** Direct corrective feedback. Even a single strong correction ("don't auto-commit",
"use rg not grep") is a CLAUDE.md candidate, because corrections recur in spirit even when the exact
words differ. Weight cross-session corrections highest.

**Fix:** Encode the correction as a rule. "Use X not Y" → a tooling-preference line. "Don't do Z" →
an explicit prohibition. "Always do W" → a standing step.

**Caveat:** Pasted code/docs can trip the markers. The digest filters markup/code lines, but verify
each hit is something the user *said*, not something they *pasted*. Discard pasted-content hits.

## 3. Most-accessed files / re-exploration (≥2×) — MEDIUM-HIGH confidence

**Signal:** The digest's "Most-accessed files" — actual Read/Edit/Write `file_path` access counts from
sliced tool inputs (no longer the weak proxy of paths mentioned in prompts). Plus repeated path
references in prompts as a secondary signal.

**Interpretation:** Files the agent opens repeatedly across sessions are the working set. If the agent
*Greps/Globs to find* the same files each session before editing them, that's rediscovery a CLAUDE.md
map would eliminate. High edit counts on one file may just be active work — distinguish "kept finding
it" from "kept changing it" by whether Read/Grep precede the Edits.

**Fix:** Add a short "key files / map" section to CLAUDE.md naming the recurring hotspots and their
role, so the agent doesn't rediscover the layout each session.

## 4. Shell-over-native — MEDIUM-HIGH confidence (now evidence-backed)

**Signal:** The digest's "Shell-over-native" line — real counts of `cat`/`grep`/`find`/`sed`/`awk`/
`head`/`tail`/`ls` found *in Bash command text* (from sliced inputs), not a Bash-vs-native name-count
guess.

**Interpretation:** Each is a Bash invocation with a first-class native equivalent (cat/head/tail→Read,
grep→Grep, find→Glob, sed/awk→Edit). Many repos (like this one) already mandate native tools; concrete
counts tell you whether the rule is being *followed*. Note legitimate Bash (build/test/git) is excluded
because those utilities aren't in the native-equivalent set.

**Fix:** If no tooling-preference rule exists, add one (prefer Read/Grep/Glob over cat/grep/find). If one
exists and the counts are high, it's a *compliance* problem, not a doc gap — say so, cite the counts,
and consider whether the rule needs to be more prominent (see #6) rather than duplicated.

## 5. Recurring commands / thrash — MEDIUM confidence

**Signal:** The digest's "Top commands" (normalized Bash signatures) and high per-session `toolUses`
with low genuine-prompt count.

**Interpretation:** A command signature repeated many times across sessions is either normal workflow
(`go build`, `go test`) or a recurring stumble. The tell is a *setup/fix* command that recurs — e.g.
`export PATH=…/go/bin` appearing every session means the environment isn't documented (this project's
exact case). High tool-use with few genuine prompts hints at retry/rediscovery loops; corroborate with
the command list before calling it.

**Fix:** For a recurring setup/workaround command, document it (a Build prerequisite, an env note). For
genuine thrash, the underlying cause usually shows up as #3 or #4.

## 6. Already-documented-but-ignored rules — reframe, don't re-propose

**Signal:** A finding's proposed fix already exists, near-verbatim, in CLAUDE.md (Phase 2 check).

**Interpretation:** The rule isn't missing — it's not being followed. Causes: buried in a wall of
text, contradicted elsewhere, too vague, or placed where it's easy to miss.

**Fix:** Don't add a duplicate. Propose making the existing rule more prominent/specific, resolving a
contradiction, or trimming surrounding noise so it stands out. Note it as a CLAUDE.md *quality*
issue.

## 7. Dead weight & context cost — LOW-MEDIUM confidence

**Signal:** CLAUDE.md rules/sections with no corresponding session signal (no related prompts,
corrections, commands, or file accesses), plus the digest's token usage — large `cache-read` and
`input` totals, and high output-tokens-per-genuine-prompt.

**Interpretation:** Rules that never correspond to anything may be stale weight; token figures
*quantify* the cost of carrying them (every turn re-reads the context). A high output-per-prompt ratio
means a lot of work per human ask — sometimes legitimate, sometimes a sign of bloated context or
missing guidance forcing rediscovery. Tokens prioritize ("which inefficiency costs most"); they don't
diagnose on their own.

**Fix:** Flag unused-looking sections for the user to confirm; suggest trimming only what they agree is
obsolete. Never auto-delete. Use token totals to *rank* which fix to do first, not as a finding by
itself.

## 8. Recurring command failures — NOT YET AVAILABLE (follow-up)

**Signal (planned):** A Bash command paired with the `tool_result` error it produced, recurring across
sessions.

**Interpretation:** This would be the richest workflow signal — an agent repeatedly hitting and
recovering from the same error wastes turns. It needs logsift to pair `tool_use_id`→`tool_result`,
which is not yet implemented. Until then, infer failures indirectly: a setup command in "Top commands"
that recurs (e.g. a PATH export) usually implies a failure it's working around.

**Fix:** When available, document the precondition that prevents the error. For now, treat recurring
setup/workaround commands (#5) as the proxy.

---

## Ranking guidance

When assembling the report, rank by: cross-session recurrence first, then strength/clarity of the
signal (explicit conversational correction > inferred pattern), then breadth of impact. Lead with the
two or three findings you are most confident in. A short, sharp report the user acts on beats an
exhaustive one they ignore.
