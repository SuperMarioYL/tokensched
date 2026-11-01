package sim

import (
	"testing"

	"github.com/SuperMarioYL/tokensched/internal/tasktree"
	"github.com/SuperMarioYL/tokensched/internal/tier"
)

func opusLeaf(id string, value float64, est int) *tasktree.Task {
	return &tasktree.Task{
		ID:        id,
		Value:     value,
		Tiers:     []tier.Tier{tier.Opus},
		EstTokens: map[tier.Tier]int{tier.Opus: est},
	}
}

func opusRoot(children ...*tasktree.Task) *tasktree.Task {
	return &tasktree.Task{
		ID:       "(root)",
		Tiers:    []tier.Tier{tier.Opus},
		Children: children,
	}
}

// TestNaiveTruncationBurnsRemainingWindow is the regression test for
// fix-naive-truncation-window-accounting: when the naive declared-order run
// hits a task that does not fit, the agent starts it and burns the rest of the
// window on work it never finishes. Before the fix the cut branch recorded
// zero spend for that partial work, so a truncated naive run reported
// spent_tokens far below the budget (repro: tasks est 150 + 10, budget 100
// printed "tokens spent 0"), contradicting the documented model — run in
// declared order until the budget is exhausted, then hard-cut everything
// after.
func TestNaiveTruncationBurnsRemainingWindow(t *testing.T) {
	root := opusRoot(
		opusLeaf("t1-huge", 9, 150),
		opusLeaf("t2-tiny", 1, 10),
	)
	cmp := ReplayWithOpts(root, 100, nil)

	if cmp.Naive.Completed != 0 || cmp.Naive.Truncated != 2 {
		t.Fatalf("naive completed=%d truncated=%d, want 0 completed / 2 truncated", cmp.Naive.Completed, cmp.Naive.Truncated)
	}
	if cmp.Naive.Spent != 100 {
		t.Fatalf("naive spent = %d, want 100 (the whole window burns on the started-but-lost task)", cmp.Naive.Spent)
	}
}

// TestNaiveReasonNamesActualTier is the regression test for
// fix-decision-reasons-truth: replayNaive hardcoded the reason "ran on opus in
// declared order (no scheduling)" while the decision's Tier is the leaf's
// highest eligible tier. A task that can only run on sonnet or haiku was
// therefore reported as having run on opus — a tier it is not even eligible
// for — on the documented machine-readable surface.
func TestNaiveReasonNamesActualTier(t *testing.T) {
	haikuOnly := &tasktree.Task{
		ID:        "summarize-thread",
		Value:     40,
		Tiers:     []tier.Tier{tier.Haiku},
		EstTokens: map[tier.Tier]int{tier.Haiku: 5000},
	}
	sonnetTop := &tasktree.Task{
		ID:        "review-diff",
		Value:     60,
		Tiers:     []tier.Tier{tier.Sonnet, tier.Haiku},
		EstTokens: map[tier.Tier]int{tier.Sonnet: 20000, tier.Haiku: 6000},
	}
	root := &tasktree.Task{
		ID:       "(root)",
		Tiers:    []tier.Tier{tier.Opus},
		Children: []*tasktree.Task{haikuOnly, sonnetTop},
	}

	cmp := ReplayWithOpts(root, 100_000, nil)
	if len(cmp.Naive.Decisions) != 2 {
		t.Fatalf("expected 2 naive decisions, got %d", len(cmp.Naive.Decisions))
	}
	for _, d := range cmp.Naive.Decisions {
		want := "ran on " + d.Tier.String() + " in declared order (no scheduling)"
		if d.Reason != want {
			t.Errorf("naive decision %q (tier %s): reason = %q, want %q", d.TaskID, d.Tier, d.Reason, want)
		}
	}
}

// TestNaiveFullRunSpendsOnlyEstimates guards the flip side: when every task
// fits, the naive run spends exactly the sum of the estimates and no window
// burn is fabricated.
func TestNaiveFullRunSpendsOnlyEstimates(t *testing.T) {
	root := opusRoot(
		opusLeaf("a", 5, 10),
		opusLeaf("b", 4, 20),
	)
	cmp := ReplayWithOpts(root, 100, nil)

	if cmp.Naive.Completed != 2 || cmp.Naive.Truncated != 0 {
		t.Fatalf("naive completed=%d truncated=%d, want 2 / 0", cmp.Naive.Completed, cmp.Naive.Truncated)
	}
	if cmp.Naive.Spent != 30 {
		t.Fatalf("naive spent = %d, want 30 (sum of estimates; no burn on a fully completing run)", cmp.Naive.Spent)
	}
}
