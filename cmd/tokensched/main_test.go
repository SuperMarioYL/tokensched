package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestParseBudgetDecimalSuffixRound is a regression test for the
// float-truncation bug in parseBudget. Before the fix, parseBudget computed
// the budget as int(f * mult); when the nearest float64 to a decimal input
// sat just below the true decimal (e.g. 4.1 -> 4.0999999999999996), the
// product could land a hair under the integer and int() truncated toward
// zero, silently returning one token fewer than the user typed with no
// error. The decimal-suffixed inputs in the first block are the ones that
// exercised the bug: under the old int(f * mult) they returned exactly one
// less (4.1m -> 4099999, 8.2m -> 8199999, 32.3k -> 32299); math.Round now
// returns the exact value the user typed. The second block holds inputs
// whose float product already lands on the integer, so the fix is a no-op
// for them (4.1k rounds exactly to 4100 under both paths).
func TestParseBudgetDecimalSuffixRound(t *testing.T) {
	cases := []struct {
		in   string
		want int
	}{
		// Decimal-suffixed inputs that exercised the off-by-one truncation.
		{"4.1m", 4_100_000},
		{"8.2m", 8_200_000},
		{"32.3k", 32_300},
		// Inputs whose float product already lands on the integer; the fix
		// must not change them.
		{"4.1k", 4_100},
		{"200k", 200_000},
		{"1.5m", 1_500_000},
		{"200000", 200_000},
		{"1.5M", 1_500_000},
	}
	for _, c := range cases {
		got, err := parseBudget(c.in)
		if err != nil {
			t.Fatalf("parseBudget(%q) returned unexpected error: %v", c.in, err)
		}
		if got != c.want {
			t.Errorf("parseBudget(%q) = %d, want %d", c.in, got, c.want)
		}
	}
}

// TestParseBudgetErrors guards the error paths: empty, whitespace, and
// nonnumeric or unknown-suffix inputs must fail instead of being silently
// coerced into a budget.
func TestParseBudgetErrors(t *testing.T) {
	for _, in := range []string{"", "   ", "abc", "1.5x", "--", "x"} {
		if _, err := parseBudget(in); err == nil {
			t.Errorf("parseBudget(%q) want error, got nil", in)
		}
	}
}

// TestParseBudgetRejectsOutOfRange is the regression test for
// fix-budget-input-validation: parseBudget converted the float64 product to
// int with no range check, so an out-of-range input hit the
// implementation-defined float64->int conversion — on arm64 `--budget 1e18m`
// (1e24) silently saturated to MaxInt64 and run ACCEPTED it as a budget; on
// amd64 the same conversion wraps to MinInt64 and the identical input errors.
// Non-finite and out-of-range products must now fail with a clean error on
// every platform.
func TestParseBudgetRejectsOutOfRange(t *testing.T) {
	for _, in := range []string{"1e18m", "-1e18m", "1e24", "9.3e18", "inf", "-inf", "nan"} {
		got, err := parseBudget(in)
		if err == nil {
			t.Errorf("parseBudget(%q) = %d, want an out-of-range error", in, got)
		}
	}
	// Boundary values that still fit in an int64 must keep parsing.
	for _, c := range []struct {
		in   string
		want int
	}{
		{"9.2e18", 9_200_000_000_000_000_000},
		{"-5k", -5_000}, // parse-level: negatives parse; commands reject them
	} {
		got, err := parseBudget(c.in)
		if err != nil {
			t.Errorf("parseBudget(%q) unexpected error: %v", c.in, err)
			continue
		}
		if got != c.want {
			t.Errorf("parseBudget(%q) = %d, want %d", c.in, got, c.want)
		}
	}
}

// TestPlanRejectsNonPositiveBudget is the second half of
// fix-budget-input-validation: `plan` used to silently accept negative (or
// zero) explicit budgets — plan --json exported "budget": -5000 while the
// terminal report hid it — even though run rejects the same input with
// "--budget must be positive". Both commands must now agree.
func TestPlanRejectsNonPositiveBudget(t *testing.T) {
	dir := t.TempDir()
	treePath := filepath.Join(dir, "tree.yaml")
	treeYAML := "root:\n  id: a\n  value: 1\n  tiers: [opus]\n  est_tokens: 10\n"
	if err := os.WriteFile(treePath, []byte(treeYAML), 0o644); err != nil {
		t.Fatalf("write tree: %v", err)
	}
	for _, in := range []string{"-5k", "0"} {
		cmd := newRootCmd()
		cmd.SetArgs([]string{"plan", treePath, "--budget", in})
		cmd.SilenceErrors = true
		if err := cmd.Execute(); err == nil {
			t.Errorf("plan --budget %q should error, got nil", in)
		}
	}
	// A valid budget still runs.
	cmd := newRootCmd()
	cmd.SetArgs([]string{"plan", treePath, "--budget", "200k"})
	cmd.SilenceErrors = true
	if err := cmd.Execute(); err != nil {
		t.Errorf("plan --budget 200k should succeed, got %v", err)
	}
}

// TestVersionLockstep is the single-source-of-truth version guard: the version
// var, the VERSION file, web/site.json content_version, and the CHANGELOG head
// entry must all agree. This test fails on any tag where a version surface was
// bumped without bumping the others — e.g. on the shipped v0.7.0 tag the
// version var was v0.4.0-dev (3 minors behind), the VERSION file was 0.7.0, and
// site.json was v0.6.0 (one minor behind). The v prefix is normalized away so
// "v0.8.0" and "0.8.0" compare equal.
func TestVersionLockstep(t *testing.T) {
	want := strings.TrimPrefix(version, "v")

	// VERSION file at the repo root (../../VERSION relative to cmd/tokensched/).
	raw, err := os.ReadFile("../../VERSION")
	if err != nil {
		t.Fatalf("read VERSION file: %v", err)
	}
	fileVer := strings.TrimSpace(string(raw))
	if fileVer != want {
		t.Errorf("VERSION file = %q, want %q (version var = %q)", fileVer, want, version)
	}

	// web/site.json content_version.
	siteBytes, err := os.ReadFile("../../web/site.json")
	if err != nil {
		t.Fatalf("read web/site.json: %v", err)
	}
	var sj struct {
		ContentVersion string `json:"content_version"`
	}
	if err := json.Unmarshal(siteBytes, &sj); err != nil {
		t.Fatalf("parse web/site.json: %v", err)
	}
	siteVer := strings.TrimPrefix(sj.ContentVersion, "v")
	if siteVer != want {
		t.Errorf("site.json content_version = %q, want %q", sj.ContentVersion, want)
	}

	// CHANGELOG.md head entry (## [X.Y.Z] - ...).
	changelogBytes, err := os.ReadFile("../../CHANGELOG.md")
	if err != nil {
		t.Fatalf("read CHANGELOG.md: %v", err)
	}
	changelogVer := changelogHeadVersion(changelogBytes)
	if changelogVer != want {
		t.Errorf("CHANGELOG head version = %q, want %q", changelogVer, want)
	}
}

// changelogHeadVersion extracts the version from the first "## [X.Y.Z]" line.
func changelogHeadVersion(data []byte) string {
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "## [") {
			rest := strings.TrimPrefix(line, "## [")
			if idx := strings.Index(rest, "]"); idx >= 0 {
				return rest[:idx]
			}
		}
	}
	return ""
}

// TestDemoTapeUsesRealSubcommands guards the recorded demo against drift from the
// CLI. docs/demo.tape recorded `tokensched schedule ...`, but the root command
// has only plan/run/version, so the demo gif rendered by .github/workflows/demo.yml
// on every tag captured `error: unknown command "schedule" for "tokensched"`.
// Every recorded `tokensched <sub>` line must name a real subcommand.
func TestDemoTapeUsesRealSubcommands(t *testing.T) {
	raw, err := os.ReadFile("../../docs/demo.tape")
	if err != nil {
		t.Fatalf("read docs/demo.tape: %v", err)
	}
	known := map[string]bool{}
	for _, c := range newRootCmd().Commands() {
		known[c.Name()] = true
	}
	checked := 0
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "Type ") {
			continue
		}
		typed := strings.TrimSpace(strings.Trim(strings.TrimSpace(strings.TrimPrefix(line, "Type ")), `"`))
		if !strings.HasPrefix(typed, "tokensched ") {
			continue
		}
		fields := strings.Fields(typed)
		if len(fields) < 2 || strings.HasPrefix(fields[1], "-") {
			continue
		}
		checked++
		if !known[fields[1]] {
			t.Errorf("docs/demo.tape records unknown subcommand %q (known: plan, run, version)", fields[1])
		}
	}
	if checked == 0 {
		t.Fatal("docs/demo.tape records no `tokensched <subcommand>` lines; the guard verified nothing")
	}
}
