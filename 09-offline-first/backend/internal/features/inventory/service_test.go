package inventory

import (
	"math"
	"testing"
)

// The service depends on a concrete *Repository (pgx), so the database
// paths cannot be faked here; the pure ranking of the supplier quote is
// what these tests pin down.

func closeEnough(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestRankCandidatesBalancesPriceAndLeftover(t *testing.T) {
	// Buying 1000 g: the exact 1000 g pack at $2.20 beats the 1500 g pack
	// at $2.50 (score 2.50 + 0.83 leftover value) and the 500 g packs at
	// $1.00 each (score 2.00 — cheapest, and the winner).
	candidates := []QuoteCandidate{
		{ID: 1, Score: 2.50, Amount: 1500, Total: 2.50},
		{ID: 2, Score: 2.20, Amount: 1000, Total: 2.20},
		{ID: 3, Score: 2.00, Amount: 1000, Total: 2.00},
	}

	ranked := rankCandidates(candidates, 1)

	if len(ranked) != 3 {
		t.Fatalf("len = %d, want 3", len(ranked))
	}
	if ranked[0].ID != 3 {
		t.Fatalf("winner = %d, want 3 (the lowest score)", ranked[0].ID)
	}
	if !ranked[0].Best || ranked[1].Best || ranked[2].Best {
		t.Fatal("only the first candidate must be flagged best")
	}
}

func TestRankCandidatesPenalizesWastefulOffers(t *testing.T) {
	// The big pack is cheaper in total but ships 400 g nobody asked for:
	// its leftover value ($1.20) pushes its score above the exact small
	// pack, so the small one wins even at a higher total price.
	candidates := []QuoteCandidate{
		{ID: 1, Score: 3.20, Amount: 1400, Total: 2.00},
		{ID: 2, Score: 2.50, Amount: 1000, Total: 2.50},
	}

	ranked := rankCandidates(candidates, 1)

	if ranked[0].ID != 2 {
		t.Fatalf("winner = %d, want 2 (the leftover penalty decides)", ranked[0].ID)
	}
}

func TestRankCandidatesScalesToIngredientUnit(t *testing.T) {
	// An ingredient measured in grams receives amounts in the base unit:
	// 2000 g stays 2000 (Gram multiplier is 1)…
	ranked := rankCandidates([]QuoteCandidate{{ID: 1, Amount: 2000, Leftover: 500}}, 1)
	if !closeEnough(ranked[0].Amount, 2000) || !closeEnough(ranked[0].Leftover, 500) {
		t.Fatalf("amount/leftover = %v/%v, want 2000/500", ranked[0].Amount, ranked[0].Leftover)
	}

	// …but for a kilogram-measured ingredient the same base amounts are
	// shown as 2 and 0.5.
	ranked = rankCandidates([]QuoteCandidate{{ID: 1, Amount: 2000, Leftover: 500}}, 1000)
	if !closeEnough(ranked[0].Amount, 2) || !closeEnough(ranked[0].Leftover, 0.5) {
		t.Fatalf("amount/leftover = %v/%v, want 2/0.5", ranked[0].Amount, ranked[0].Leftover)
	}
}

func TestRankCandidatesEmptyList(t *testing.T) {
	ranked := rankCandidates(nil, 1)
	if ranked != nil || len(ranked) != 0 {
		t.Fatalf("rankCandidates(nil) = %v, want empty", ranked)
	}
}
