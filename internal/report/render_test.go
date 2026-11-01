package report

import (
	"math"
	"strings"
	"testing"

	"github.com/SuperMarioYL/tokensched/internal/sim"
	"github.com/SuperMarioYL/tokensched/internal/tier"
)

// comparisonWith builds a Comparison with the given naive/scheduled completion
// and value shapes, mirroring the headline table inputs.
func comparisonWith(naiveCompleted, naiveTruncated, schedCompleted, schedTruncated int, naiveValue, schedValue float64) sim.Comparison {
	return sim.Comparison{
		Budget:     100,
		Overrun:    100,
		NaiveCount: 3,
		Naive: sim.Outcome{
			Strategy:  "hard-truncation",
			Spent:     100,
			Value:     naiveValue,
			Completed: naiveCompleted,
			Truncated: naiveTruncated,
		},
		Scheduled: sim.Outcome{
			Strategy:  "scheduled",
			Spent:     100,
			Value:     schedValue,
			Completed: schedCompleted,
			Truncated: schedTruncated,
		},
		ValueSaved: schedValue - naiveValue,
		TasksSaved: schedCompleted - naiveCompleted,
	}
}

// TestComparisonSummaryNegativeTasksSaved is the regression test for
// fix-comparison-negative-tasks-saved: when the scheduled run completes FEWER
// tasks than naive but recovers more value (the value-per-token greedy keeps
// one big high-value task and preempts two smaller ones the naive
// declared-order run completed), the old summary printed a green-check
// "saved -1 more task(s) and +2.0 realised value". The summary must state the
// trade-off honestly and carry no success check.
func TestComparisonSummaryNegativeTasksSaved(t *testing.T) {
	c := comparisonWith(2, 1, 1, 2, 8.0, 10.0)
	out := Comparison(c)
	if strings.Contains(out, "-1 more task(s)") {
		t.Errorf("summary still prints a negative saved-count:\n%s", out)
	}
	if !strings.Contains(out, "completed 1 fewer task(s) but recovered +2.0 realised value") {
		t.Errorf("summary missing the honest fewer-tasks-but-more-value sentence:\n%s", out)
	}
	// The trade-off case is not a win: no green check on the summary line.
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "fewer task(s)") && strings.Contains(line, "✓") {
			t.Errorf("trade-off summary must not carry a success check: %q", line)
		}
	}
}

// TestComparisonSummaryWinKeepsWording guards the happy path: a genuine win
// keeps the "saved N more task(s)" sentence with the check.
func TestComparisonSummaryWinKeepsWording(t *testing.T) {
	c := comparisonWith(1, 2, 3, 0, 10.0, 258.45)
	out := Comparison(c)
	if !strings.Contains(out, "✓ scheduled-yield saved 2 more task(s) and +248.4 realised value") {
		t.Errorf("win summary missing or reworded:\n%s", out)
	}
}

// TestTreeReportHugeDemandStaysPositive is the terminal half of
// fix-naive-demand-overflow: Tree summed the top-tier estimates locally, so the
// same two-MaxInt tree printed a negative demand and claimed it fit the budget.
func TestTreeReportHugeDemandStaysPositive(t *testing.T) {
	root := tree(
		leaf("a", 10, map[tier.Tier]int{tier.Opus: math.MaxInt, tier.Sonnet: 0, tier.Haiku: 0}),
		leaf("b", 9, map[tier.Tier]int{tier.Opus: math.MaxInt, tier.Sonnet: 0, tier.Haiku: 0}),
	)
	out := Tree(root, 100_000)
	if strings.Contains(out, "demand = -") {
		t.Fatalf("tree report shows a negative naive demand:\n%s", out)
	}
	if strings.Contains(out, "fits budget") {
		t.Fatalf("tree report claims a ~2*MaxInt demand fits a 100k budget:\n%s", out)
	}
	if !strings.Contains(out, "overruns budget") {
		t.Fatalf("tree report should state the overrun:\n%s", out)
	}
}

// TestHumanIntExactCounts is the regression test for
// quality-token-count-display: humanInt rounded any value >= 10000 to one
// decimal k (10050 -> "10.1k", 197550 -> "197.6k") and never used the m suffix
// the CLI accepts (--budget 1m printed "1000k"). A printed token count is the
// number the operator compares against the plan, so it must be exact.
func TestHumanIntExactCounts(t *testing.T) {
	cases := []struct {
		in   int
		want string
	}{
		{1_000_000, "1m"},
		{2_000_000, "2m"},
		{200_000, "200k"},
		{1_234_000, "1234k"},
		{197_500, "197500"},
		{10_050, "10050"},
		{999, "999"},
		{0, "0"},
	}
	for _, c := range cases {
		if got := humanInt(c.in); got != c.want {
			t.Errorf("humanInt(%d) = %q, want %q", c.in, got, c.want)
		}
	}
}

// TestComparisonSummaryNoImprovement covers the flat case: no fewer tasks, no
// more value => the neutral sentence without a check.
func TestComparisonSummaryNoImprovement(t *testing.T) {
	c := comparisonWith(2, 1, 2, 1, 8.0, 8.0)
	out := Comparison(c)
	if !strings.Contains(out, "did not beat the naive run") {
		t.Errorf("flat case missing the neutral sentence:\n%s", out)
	}
	if strings.Contains(out, "✓") {
		t.Errorf("flat case must not carry a success check:\n%s", out)
	}
}
