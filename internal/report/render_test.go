package report

import (
	"strings"
	"testing"

	"github.com/SuperMarioYL/tokensched/internal/sim"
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
