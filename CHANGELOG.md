# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [0.11.0] - 2026-12-09

### Fixed

- **A misspelled task-tree key is a parse error instead of free work.**
  `tasktree.Parse` (internal/tasktree/tasktree.go) decoded with a plain
  `yaml.Unmarshal`, so any key the loader did not model was silently dropped: a
  leaf spelling its cost `est_token: 50000` parsed as a zero-cost task, and `run`
  reported `fits on opus at 0 tok (v/tok=inf); kept` with a confident realised
  value, zero spend, and "naive plan fits — headroom 200k tokens". The tree is now
  decoded with `KnownFields(true)` so an unknown field is an error naming the
  line. A file that declares both `root:` and `tasks:` — previously planned as the
  root with the entire `tasks:` forest silently dropped — is rejected as
  ambiguous (`internal/tasktree/tasktree_test.go`).

- **Case-duplicate `est_tokens` keys are rejected instead of flipping the
  estimate per run.** Tier names are case-insensitive (`tier.Parse` lowercases
  them), so `est_tokens: {opus: 100, OPUS: 900}` resolved both keys to Opus and
  the raw-map iteration order picked the winner: the same file printed a naive
  demand of `900` tokens on seven runs and `100` on the eighth. `decodeEstTokens`
  now tracks the source spelling per resolved tier and fails with an error naming
  both keys (`internal/tasktree/tasktree_test.go`).

- **A policy file no longer fails open on an unknown key or an unsupported
  strategy.** `policy.Parse` (internal/policy/policy.go) modelled only the
  `preemption` block and ignored every other key, so `preempt_below_val: 50`
  (missing "ue") parsed cleanly and the value floor was silently absent —
  `run --json` reported `preempt_below_value: 0, active: false` while the user
  believed the floor was on. The documented `strategy` knob was never read:
  `strategy: fifo` ran value-per-token anyway. Policy files are now decoded with
  `KnownFields(true)` over the documented shape (budget, strategy, preemption,
  tiers; the reference-only values stay unapplied as the file states), and any
  `strategy` other than `value-per-token` is rejected
  (`internal/policy/policy_test.go`; policy.example.yaml now says which keys are
  reference-only and that unknown keys are errors).

- **The recorded demo runs a command that exists.** `docs/demo.tape` typed
  `tokensched schedule ...`, but the CLI has only `plan`, `run` and `version`, so
  the gif rendered by `.github/workflows/demo.yml` on every tag captured
  `error: unknown command "schedule" for "tokensched"`. The tape now records
  `tokensched run ...`, and a test reads the tape and fails if any recorded
  `tokensched <sub>` line names an unknown subcommand
  (`cmd/tokensched/main_test.go`).

## [0.10.0] - 2026-11-02

### Fixed

- **Hard-truncation reasons name the tier the task actually ran on.** `replayNaive`
  (internal/sim/replay.go:109) hardcoded the reason `"ran on opus in declared order
  (no scheduling)"` while the same decision carried the leaf's real top tier, so a
  task eligible only for Sonnet or Haiku was reported as having run on Opus on the
  `run --json` surface. A tree with a Haiku-only leaf and a Sonnet-top leaf now
  reports `"ran on haiku ..."` / `"ran on sonnet ..."`
  (`internal/sim/replay_test.go`).

- **A zero-value, zero-cost task no longer claims infinite value-per-token.**
  `vptStr` (internal/budget/allocator.go) returned `"inf"` for every estimate <= 0,
  but the admission ranking gives a zero-value zero-cost task v/tok 0 and places it
  last, so its own reason contradicted its own ranking. The reason now reports
  `v/tok=0` for that case and keeps `inf` only for positive-value free work
  (`internal/budget/allocator_test.go`).

- **Non-finite `value` and `preempt_below_value` inputs are rejected at parse time.**
  `Validate` (internal/tasktree/tasktree.go) and `policy.Parse`
  (internal/policy/policy.go) only compared against zero, so the legal YAML scalars
  `.nan` and `.inf` passed. A NaN task value made the terminal report print `NaN`
  (and `+NaN` in the summary) while `run --json` exited 1 with the raw encoder error
  `json: unsupported value: NaN`; `+Inf` also ranked the task ahead of every
  finite-cost task. A NaN threshold silently disabled the value floor on the
  terminal path (because `Hook()` tests `> 0`) while `--json` failed to encode it.
  Both now fail with `value must be finite` / `preempt_below_value must be finite`
  on every surface (`internal/tasktree/tasktree_test.go`,
  `internal/policy/policy_test.go`).

- **Naive all-top-tier demand can no longer overflow to a negative number.**
  The demand rule was duplicated as a plain `int` sum in `budget.PredictOverrun`,
  `report.Tree` and `report.TreeJSON`; two leaves quoting `est_tokens:
  9223372036854775807` wrapped the total to `-2`, so `plan --budget 100k` printed
  `naive all-top-tier demand = -2 tokens (fits budget, headroom 100.0k)` and `run`
  reported `overrun_tokens: 0` for a tree demanding ~1.8e19 tokens. A single
  overflow-safe `budget.NaiveDemand` (saturating at `math.MaxInt`) now owns the rule
  and all three surfaces call it (`internal/budget/allocator_test.go`,
  `internal/report/json_test.go`, `internal/report/render_test.go`).

### Changed

- **Printed token counts are exact, and whole millions use the `m` suffix.**
  `humanInt` (internal/report/render.go) rounded every value >= 10000 to one
  decimal `k` (`--budget 10050` printed `10.1k`, `197550` printed `197.6k`) and never
  used the `m` suffix `parseBudget` accepts (`--budget 1m` printed `1000k`). It now
  abbreviates only exact thousands (`200k`) and exact millions (`1m`) and prints any
  other count exactly, so the report never shows a different number from the one
  declared or spent (`internal/report/render_test.go`). The committed demo JSON is
  byte-identical: the shipped example has no zero-cost leaves and its naive keeps
  all run on Opus.

## [0.9.0] - 2026-09-22

### Fixed

- **The naive hard-truncation replay now counts the window it burns on the task it loses.**
  `replayNaive` (internal/sim/replay.go) cut at the first task that did not fit and
  recorded zero spend for the partial work, so a truncated naive run under-reported
  what hard truncation costs — a 150+10-token tree on a 100-token budget printed
  "tokens spent 0" although the whole window burns on the started-but-lost task. A
  truncated naive run now reports `spent == budget`, matching the documented model
  ("run in declared order until the budget is exhausted, then hard-cut everything
  after"); a fully completing run still spends exactly the sum of its estimates.
  The package's first unit tests (`internal/sim/replay_test.go`) pin both cases.

- **The headline comparison summary no longer prints a check-marked negative.**
  `Comparison()` (internal/report/render.go) rendered "✓ scheduled-yield saved
  -1 more task(s) and +2.0 realised value" when the value-per-token greedy run
  completed fewer tasks than the naive declared-order run but recovered more value
  (one big high-value task blocks two smaller ones the naive run completed). The
  summary now states the trade-off honestly ("completed 1 fewer task(s) but
  recovered +2.0 realised value", no success check) and gives the no-improvement
  case neutral wording; `internal/report/render_test.go` pins the win, trade-off,
  and flat shapes.

- **`--budget` validation is now strict and platform-independent.** `parseBudget`
  (cmd/tokensched/main.go) converted the float64 product to int with no range
  check, so `--budget 1e18m` (1e24) silently saturated to MaxInt64 on arm64 —
  `run` accepted it as a legitimate budget — while the identical input errored on
  amd64. And `plan --budget -5k` was silently accepted: `plan --json` exported
  `"budget": -5000` while `run` rejected the same input. Non-finite and
  out-of-int64-range products now fail with a clean "budget is out of range" error
  before conversion, and `plan` rejects a non-positive explicit budget with the
  same "--budget must be positive" message `run` uses
  (`cmd/tokensched/main_test.go`).

## [0.8.0] - 2026-09-04

### Fixed

- **Source builds now report the shipped version instead of a stale dev placeholder.**
  `cmd/tokensched/main.go` held `var version = "v0.4.0-dev"` — a placeholder 3
  minor versions behind the shipped v0.7.0 tag. Release builds overrode it via
  goreleaser ldflags (`-X main.version={{.Version}}`), but a source build
  (`go build ./cmd/tokensched` without ldflags) printed `tokensched v0.4.0-dev`.
  The default now tracks the VERSION file so both paths agree, and a lockstep
  version test (`TestVersionLockstep`) asserts the `version` var, the VERSION
  file, `web/site.json` `content_version`, and the CHANGELOG head entry all
  agree — the test fails on any tag where a surface is bumped without the
  others.

- **`web/site.json` `content_version` no longer lags one minor behind.**
  The site's `content_version` was `"v0.6.0"` on the shipped v0.7.0 tag — the
  v0.7.0 ship commit did not touch `site.json`, leaving the Pages site banner a
  full minor behind for the entire v0.7.0 lifetime. Now bumped to `v0.8.0` and
  covered by the lockstep version test so the drift cannot recur silently.

## [0.7.0] - 2026-08-25

### Fixed

- **Per-tier `est_tokens` scaling no longer under-counts by one token.**
  `decodeEstTokens` (scalar shorthand) and `inferEstimate` (the map fill loop)
  computed per-tier estimates as `int(float64(base) * ratio)`, the same
  float-truncation pattern `parseBudget` was fixed for in v0.6.0. When the
  float product of the base estimate and the tier `CostMult` ratio (e.g. Haiku
  0.12) landed a hair below the integer, `int()` truncated toward zero and
  silently returned one token fewer than the ratio implied, with no error.
  For a scalar `est_tokens: 33333` the Haiku tier returned `3999` instead of
  `4000` (33333 * 0.12 = 3999.96); the same defect recurred on the inferred
  path where the opus->sonnet->haiku fill could compound the one-token loss.
  The existing `TestParseEstTokensScalarStillScales` only asserted Sonnet
  (40000), whose 0.40 ratio sits above the integer, so the Haiku under-count
  shipped uncaught. Both scaling sites now use `math.Round`, mirroring the
  v0.6.0 `parseBudget` fix, and the regression is locked in with Haiku
  assertions (`33333 -> 4000`) on both the scalar and inferred paths.

## [0.6.0] - 2026-08-21

### Fixed

- **`--budget` decimal-suffixed values no longer under-count by one token.**
  `parseBudget` computed the budget as `int(f * mult)` where `f` came from
  `strconv.ParseFloat` on the suffix-stripped string. For decimal-suffixed
  inputs whose nearest `float64` sits just below the true decimal (e.g.
  `4.1m`, `8.2m`, `32.3k`), the product landed a hair under the integer and
  `int()` truncated toward zero, silently returning one token fewer than the
  user typed with no error (`4.1m` -> `4,099,999` instead of `4,100,000`).
  The README-documented examples (`200k`, `1.5m`) land on exact `float64`
  representations and were unaffected, which is why this went unnoticed.
  `parseBudget` now uses `math.Round`, so the explicit budget number is read
  exactly for every decimal-suffixed input.

## [0.4.0] - 2026-07-17

### Added

- **`prefer_downtier: false` now actually preempts instead of down-tiering.**
  v0.3.0 made the `preempt_below_value` policy knob reachable from the CLI but
  left the policy file's second documented knob, `prefer_downtier`, as a
  reported-only no-op (`run --json` echoed it but the scheduler always down-tiered
  before preempting). As of v0.4.0 a `prefer_downtier: false` policy switches the
  allocator to preempt-before-down-tier: a sub-task whose top tier does not fit
  the remaining budget is dropped outright instead of being salvaged on a cheaper
  model, so a tight budget drops low-priority work rather than degrading it.
  `run --json`'s `policy.active` now honestly reflects the change (true for
  `prefer_downtier: false` even with no `preempt_below_value`).

### Fixed

- **`run --json` and the terminal report now agree on overrun vs headroom.**
  The JSON document emitted a raw (possibly negative) `overrun_tokens` when the
  tree fit the budget, while the terminal report clamped it to 0 and never
  mentioned headroom — so a harness parsing `run --json` saw
  `overrun_tokens: -50000` with no way to distinguish overrun from headroom.
  `overrun_tokens` is now clamped to `>= 0` on both surfaces and a new
  `headroom_tokens` field reports the budget surplus; the terminal report says
  "naive plan fits — headroom N tokens" instead of silently clamping.
- **Contradictory `est_tokens` for a non-eligible tier now fail fast.** A task
  declaring `tiers: [opus]` but quoting `est_tokens: {haiku: 5000}` previously
  stored the haiku estimate and then silently ignored it (Haiku is never selected
  because it is not in the allowed tiers), hiding a misconfiguration the user
  very likely intended as "Haiku is eligible". `tasktree` now rejects it with a
  clear error naming the offending tier.

## [0.3.0] - 2026-06-27

### Added

- **`run --policy <file>` — the pluggable preemption policy is now reachable.**
  A new `internal/policy` package parses the `preemption` block of a policy file
  (`preempt_below_value`, `prefer_downtier`) into a preemption hook and forwards
  it to the scheduler. Before this release the knobs were documented in
  `policy.example.yaml` and existed in code (`schedule.PreemptBelow`, the
  `PreemptionHook` type), but the CLI always passed a `nil` hook, so the
  project's pluggable-policy primitive was unreachable from the binary.
  `run --budget 100k --policy policy.example.yaml` now applies the file's
  preemption policy; a positive `preempt_below_value` preempts every sub-task
  whose declared value is below the threshold, and a `0`/absent threshold is a
  no-op identical to a run with no `--policy`.
- **Effective policy in `run --json`.** The `run --json` document now carries a
  `policy` object (`source`, `preempt_below_value`, `prefer_downtier`, `active`)
  so a calling harness can confirm exactly which preemption policy was applied.

### Fixed

- **Overrun relaxation no longer over-degrades a single branch.** When the
  scheduler had to relax tasks to fit a budget, it ranked victims by raw
  realised value — but relaxing (down-tiering) a task lowers its realised value,
  so the same just-relaxed task was re-selected and marched all the way to the
  floor before any sibling low-value task was touched. Victim selection now
  ranks by value *density* (realised value per allocated token, stable under
  down-tiering) and prefers a still-down-tierable task over an already-floored
  one, so relaxation spreads evenly across the lowest-value frontier.

## [0.2.0] - 2026-06-19

### Added

- **`--json` output for `plan` and `run`.** Both commands now accept `--json` to
  emit a stable, machine-readable document instead of the lipgloss terminal
  report — `plan --json` carries every leaf (value, tiers, top tier, initial
  tokens) plus the naive demand and overrun; `run --json` carries both
  strategies' per-task decisions and the headline value/tasks saved. This makes
  the scheduler directly consumable from an agent harness (no ANSI, no table
  parsing); a preempted task serialises with an empty `tier`.

### Fixed

- **Zero-cost tasks are no longer mis-ranked.** A sub-task whose top-tier
  estimate is `0` is free realised value (unbounded value-per-token), but the
  greedy allocator was assigning it a value-per-token of `0` — ranking it *last*
  instead of *first*. Such tasks now sort ahead of every finite-cost task, so
  free value is admitted first and is never the first thing cut.

## [0.1.1] - 2026-06-19

### Added

- **Release artifacts.** Tagged builds now ship cross-platform binaries
  (linux/macOS/windows × amd64/arm64) + `checksums.txt` via GoReleaser, attached
  to the GitHub Release — `go install` is no longer the only way to get it.
- **Animated demo.** `docs/demo.tape` is rendered to `assets/demo.gif` in CI (vhs).

### Changed

- **README.** Added a dark/light architecture diagram (`<picture>` + bespoke SVG)
  and aligned the layout to the house visual style.

## [0.1.0] - 2026-06-18

### Added

- **m1 — task-tree model & `plan`.** Parse a YAML task tree (sub-tasks with a
  declared `value`, per-tier `est_tokens`, and eligible `tiers`) into an
  in-memory `*tasktree.Task` tree, with validation (value ≥ 0, non-empty tiers,
  unique ids). `tokensched plan <tree.yaml>` prints the tree with each leaf's
  initial top-tier budget and the naive all-top-tier demand vs the budget.
- **m2 — allocate, preempt & `run`.** A greedy `budget.Allocator` distributes a
  fixed token budget by descending value-per-token and predicts overrun; the
  `schedule` package resolves overrun by down-tiering the lowest-marginal-value
  task (Opus → Sonnet → Haiku) and preempting only when a task is not
  down-tierable. `tokensched run <tree.yaml> --budget <N>` replays naive
  hard-truncation against the scheduled run and prints the
  "hard-truncation vs scheduled-yield" comparison.
- **m3 — report & importable allocator API.** A lipgloss terminal report renders
  the per-task decisions (keep / down-tier / preempt + reason + allocated tokens)
  and the before/after comparison table. The `budget` package exposes a stable,
  importable API — the `Allocator` interface, the `PreemptionHook`, and the
  `tier` cost/capability coefficients — so the allocator can be vendored into an
  agent harness.

[0.11.0]: https://github.com/SuperMarioYL/tokensched/releases/tag/v0.11.0
[0.10.0]: https://github.com/SuperMarioYL/tokensched/releases/tag/v0.10.0
[0.9.0]: https://github.com/SuperMarioYL/tokensched/releases/tag/v0.9.0
[0.8.0]: https://github.com/SuperMarioYL/tokensched/releases/tag/v0.8.0
[0.7.0]: https://github.com/SuperMarioYL/tokensched/releases/tag/v0.7.0
[0.6.0]: https://github.com/SuperMarioYL/tokensched/releases/tag/v0.6.0
[0.5.0]: https://github.com/SuperMarioYL/tokensched/releases/tag/v0.5.0
[0.4.0]: https://github.com/SuperMarioYL/tokensched/releases/tag/v0.4.0
[0.3.0]: https://github.com/SuperMarioYL/tokensched/releases/tag/v0.3.0
[0.2.0]: https://github.com/SuperMarioYL/tokensched/releases/tag/v0.2.0
[0.1.0]: https://github.com/SuperMarioYL/tokensched/releases/tag/v0.1.0
