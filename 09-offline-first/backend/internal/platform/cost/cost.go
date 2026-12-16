// Package cost keeps the denormalized recipe cost cache in sync.
//
// recipes.total_price is a cache of the current cost: reads never recurse
// through subrecipes. Every write that can change a cost calls
// RecalculateFromSeeds in the same transaction with the recipes directly
// affected by the write. The helper expands that set to every ancestor
// (recipes that use an affected recipe as a subrecipe) and rewrites only
// those rows, so an inventory price change does not touch unrelated recipes.
package cost

import (
	"context"

	"github.com/jackc/pgx/v5/pgconn"
)

// Querier is the narrow SQL surface needed by the recalculation. Both
// *pgxpool.Pool and pgx.Tx implement it, which lets callers run the update
// inside the same transaction as the write that invalidated the cache.
type Querier interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
}

// AffectedCTE expands the seed recipe ids ($1) into every recipe whose cost
// depends on them: the seeds plus every recipe that uses one of them as a
// subrecipe, directly or transitively (the reverse subrecipe graph, child →
// parents).
//
// It is exported as a CTE body — the caller prefixes "WITH RECURSIVE" — so
// the price cache can compose the same walk into its own UPDATE: both caches
// must agree on which recipes a write touches, and neither may walk the graph
// on its own.
const AffectedCTE = `
seeds AS (
	SELECT DISTINCT id FROM unnest($1::int[]) AS s(id)
),
affected AS (
	SELECT id FROM seeds

	UNION

	SELECT parent.recipe_id
	FROM recipe_steps parent
	JOIN affected child ON child.id = parent.sub_recipe_id
	WHERE parent.type = 'subrecipe'
	  AND parent.sub_recipe_id IS NOT NULL
)`

// recalculateFromSeedsSQL recomputes recipes.total_price for the seed recipes
// and every recipe in cost.AffectedCTE.
//
// The occurrences CTE walks downward from every affected recipe, following
// the path array to stop a cycle and to count a repeated subrecipe once per
// step. Costs are calculated from raw ingredients rather than from cached
// child totals, so the order in which rows are updated cannot leave a parent
// with a stale child cost.
const recalculateFromSeedsSQL = `WITH RECURSIVE ` + AffectedCTE + `,
occurrences AS (
	SELECT affected.id AS root_id, affected.id AS id, ARRAY[affected.id] AS path
	FROM affected

	UNION ALL

	SELECT
		occurrence.root_id,
		step.sub_recipe_id,
		occurrence.path || step.sub_recipe_id
	FROM occurrences occurrence
	JOIN recipe_steps step
	  ON step.recipe_id = occurrence.id
	 AND step.type = 'subrecipe'
	 AND step.sub_recipe_id IS NOT NULL
	WHERE NOT step.sub_recipe_id = ANY(occurrence.path)
),
needed AS (
	SELECT DISTINCT id FROM occurrences
),
direct AS (
	SELECT
		ri.recipe_id,
		COALESCE(SUM(
			CASE
				WHEN recipe_unit.unit_type = ingredient_unit.unit_type
				THEN ri.quantity
					* recipe_unit.base_multiplier
					* COALESCE(iup.price_per_base_unit, 0)
				ELSE 0
			END
		), 0) AS cost
	FROM recipe_ingredients ri
	JOIN ingredients ing ON ing.id = ri.ingredient_id
	JOIN units recipe_unit ON recipe_unit.id = ri.unit_id
	JOIN units ingredient_unit ON ingredient_unit.id = ing.unit_id
	LEFT JOIN ingredient_unit_prices iup
	  ON iup.ingredient_id = ri.ingredient_id
	 AND iup.unit_type = recipe_unit.unit_type
	JOIN needed ON needed.id = ri.recipe_id
	GROUP BY ri.recipe_id
)
UPDATE recipes recipe
SET total_price = ROUND(COALESCE((
		SELECT SUM(COALESCE(direct.cost, 0))
		FROM occurrences occurrence
		LEFT JOIN direct ON direct.recipe_id = occurrence.id
		WHERE occurrence.root_id = recipe.id
	), 0), 2),
	cost_updated_at = NOW()
WHERE recipe.id IN (SELECT id FROM affected)
`

// RecalculateFromSeeds refreshes recipes.total_price for the given seed
// recipes and all of their ancestors. An empty seed list is a no-op, which
// lets callers skip the query when an ingredient or unit is unused.
func RecalculateFromSeeds(ctx context.Context, q Querier, seedIDs []int) error {
	if len(seedIDs) == 0 {
		return nil
	}
	_, err := q.Exec(ctx, recalculateFromSeedsSQL, seedIDs)
	return err
}
