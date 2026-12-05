// Package cost keeps the denormalized recipe cost cache in sync.
//
// recipes.total_price is a cache of the current cost: reads never recurse
// through subrecipes. Every write that can change a cost calls
// RecalculateFromSeeds in the same transaction with the recipes directly
// affected by the write. The helper expands that set to every ancestor
// (recipes that use an affected recipe as a subrecipe) and rewrites only
// those rows, so a presentation price change does not touch unrelated
// recipes.
//
// The cost of one ingredient line is decided by best_presentation_line_cost
// (migration 004): the presentation whose package is the closest one that
// still covers what the line needs (a big recipe takes the big
// presentation, a small recipe the small one), paid proportionally to what
// is used — the leftover is never charged to the recipe. When no single
// package covers the need, the biggest one is bought several times, still
// charged by what is used.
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

// recalculateFromSeedsSQL recomputes recipes.total_price for the seed recipes
// and every recipe that uses one of them as a subrecipe, directly or
// transitively.
//
// The affected set walks the reverse subrecipe graph (child → parents). The
// occurrences CTE then walks downward from every affected recipe, following
// the path array to stop a cycle and to count a repeated subrecipe once per
// step. Costs are calculated from raw ingredients rather than from cached
// child totals, so the order in which rows are updated cannot leave a parent
// with a stale child cost.
const recalculateFromSeedsSQL = `
WITH RECURSIVE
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
),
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
                                THEN COALESCE(sel.line_cost, 0)
                                ELSE 0
                        END
                ), 0) AS cost
        FROM recipe_ingredients ri
        JOIN ingredients ing ON ing.id = ri.ingredient_id
        JOIN units recipe_unit ON recipe_unit.id = ri.unit_id
        JOIN units ingredient_unit ON ingredient_unit.id = ing.unit_id
        LEFT JOIN LATERAL best_presentation_line_cost(
                ri.ingredient_id,
                ingredient_unit.unit_type,
                ri.quantity * recipe_unit.base_multiplier
        ) sel ON true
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
