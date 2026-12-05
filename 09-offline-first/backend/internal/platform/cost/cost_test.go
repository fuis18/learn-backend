package cost

import (
	"context"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

type fakeQuerier struct {
	calls int
	args  []any
}

func (f *fakeQuerier) Exec(_ context.Context, _ string, args ...any) (pgconn.CommandTag, error) {
	f.calls++
	f.args = args
	return pgconn.CommandTag{}, nil
}

func TestRecalculateFromSeedsNoopWithoutSeeds(t *testing.T) {
	q := &fakeQuerier{}

	if err := RecalculateFromSeeds(context.Background(), q, nil); err != nil {
		t.Fatalf("RecalculateFromSeeds() error = %v", err)
	}
	if q.calls != 0 {
		t.Fatalf("Exec calls = %d, want 0", q.calls)
	}
}

func TestRecalculateFromSeedsPassesSeeds(t *testing.T) {
	q := &fakeQuerier{}
	seeds := []int{3, 5}

	if err := RecalculateFromSeeds(context.Background(), q, seeds); err != nil {
		t.Fatalf("RecalculateFromSeeds() error = %v", err)
	}
	if q.calls != 1 {
		t.Fatalf("Exec calls = %d, want 1", q.calls)
	}
	if len(q.args) != 1 {
		t.Fatalf("Exec args = %d, want 1", len(q.args))
	}
	got, ok := q.args[0].([]int)
	if !ok {
		t.Fatalf("Exec arg type = %T, want []int", q.args[0])
	}
	if !slices.Equal(got, seeds) {
		t.Fatalf("Exec seeds = %v, want %v", got, seeds)
	}
}
