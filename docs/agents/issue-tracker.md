# Issue tracker: Local Markdown + GitHub Issues

Specs and tickets live as markdown files in `docs/plans/` — the agent-facing source of truth, versioned with the code and readable offline. Every spec and ticket **must also be published as a GitHub Issue** in `CTol10/ecommerce-cs-agent`, which serves as the human-facing board (labels, discussion, PR linkage). The two must stay consistent; the local file wins, and the issue is corrected in the same delivery.

## Conventions

- One feature per directory: `docs/plans/<feature-slug>/`
- The spec is `docs/plans/<feature-slug>/spec.md`
- Implementation issues are one file per ticket at `docs/plans/<feature-slug>/issues/<NN>-<slug>.md`, numbered from `01`, never a single combined tickets file
- Triage state is recorded as a `Status:` line near the top of each file (see `triage-labels.md` for the role strings)
- Once published, the GitHub issue number is recorded as `Issue: #N` near the top; `Blocked by: NN` keeps local ticket numbers, and the issue body lists the corresponding `#N`
- Comments and conversation history append to the bottom of the file under a `## Comments` heading

## Publishing (mandatory)

When a skill says "publish to the issue tracker":

1. Create or update the local file first — it is the source.
2. Publish the file's content as a GitHub issue, prefixed with one header line linking back to the file on `main`:
   - spec: `gh issue create --title "[<feature>] spec: <title>" --label spec --label <triage-label> --body-file <tmp>`
   - ticket: `gh issue create --title "[<feature>] NN <ticket title>" --label ticket --label <triage-label> --body-file <tmp>`
   - Body = the local file's content verbatim. Do not write a second summary — two copies drift.
   - Chinese body text must go into a UTF-8 temp file and be submitted with `--body-file`; never inline it in the command (`-b`), because on Windows the shell encodes it as GBK and GitHub shows mojibake. After creating, verify with `gh issue view <N>`.
3. Record `Issue: #N` in the local file header.
4. Re-publish after any scope, acceptance-criteria or `Status:` change: `gh issue edit <N> --body-file <tmp> --add-label ... --remove-label ...`.
5. If `gh` is unavailable/unauthenticated or publishing fails, stop at Gate 2/Gate 3 and report. An unpublished spec or ticket does not pass the gate.

## Labels

Triage labels mirror the local `Status:` line, exactly one at a time (see `triage-labels.md`):

| Local `Status:` | GitHub label |
| --------------- | ------------ |
| `needs-triage`  | `needs-triage` |
| `needs-info`    | `needs-info` |
| `ready-for-agent` | `ready-for-agent` |
| `ready-for-human` | `ready-for-human` |
| `wontfix`       | `wontfix` |

Type labels: `spec`, `ticket` — exactly one per issue. Apply type labels at publication; when `Status:` changes, update the triage label in the same commit that changes the file.

## Dependencies

Local `Blocked by: 01, 02` keeps ticket numbers; the GitHub issue body adds `Blocked by #12, #15`. An issue is unblocked when every referenced issue is closed.

## Discussion

Local `## Comments` remains the handoff record. Human discussion may happen on the issue: before resuming a ticket, run `gh issue view <N> --comments` and copy any decision into the local `## Comments`; do not act on advice that exists only on GitHub.

## PR linkage

The PR body references issues explicitly:

- `Part of #<spec issue>`
- `Closes #<ticket issue>` (auto-closes on merge into `main`)

When a PR opens, comment its link on the ticket issue and sync the label to `ready-for-human`. With stacked PRs (base = previous ticket branch), `Closes #N` does not fire on the first merge; keep it in the final PR and verify the issue closed once the stack lands on `main`.

## Wayfinding operations

Used by `/wayfinder`. The **map** is a file with one **child** file per ticket.

- **Map**: `docs/plans/<effort>/map.md` (the Notes / Decisions-so-far / Fog body).
- **Child ticket**: `docs/plans/<effort>/issues/NN-<slug>.md`, numbered from `01`, with the question in the body. A `Type:` line records the ticket type (`research`/`prototype`/`grilling`/`task`); a `Status:` line records `claimed`/`resolved`.
- **Blocking**: a `Blocked by: NN, NN` line near the top. A ticket is unblocked when every file it lists is `resolved`.
- **Frontier**: scan `docs/plans/<effort>/issues/` for files that are open, unblocked, and unclaimed; first by number wins.
- **Claim**: set `Status: claimed` and save before any work.
- **Resolve**: append the answer under an `## Answer` heading, set `Status: resolved`, then append a context pointer (gist + link) to the map's Decisions-so-far in `map.md`.
