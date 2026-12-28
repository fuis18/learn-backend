// Package price keeps the denormalized product price cache in sync.
//
// products.price is a cache of the current bundle cost: reads never
// aggregate the items. Every write that can change a cost calls Recalculate
// in the same transaction as the write, with the ingredients and the recipe
// seeds directly affected by it. Recipe seeds are expanded to their ancestors
// with the very walk the recipe cache uses (cost.AffectedCTE), so a recipe
// that changed because a subrecipe changed also refreshes the products that
// point at it.
//
// The pattern mirrors package cost on purpose: write-through invalidation in
// the transaction of the write that stale the cache, never a recompute on
// read.
package price

import (
	"context"

	"github.com/jackc/pgx/v5/pgconn"

	"offline-first/internal/platform/cost"
)

// Querier is the narrow SQL surface needed by the recalculation. Both
// *pgxpool.Pool and pgx.Tx implement it, which lets callers run the update
// inside the same transaction as the write that invalidated the cache.
type Querier interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
}

// priceExpr is the cached value of one product: the sum of (unit price ×
// quantity) of its lines. A recipe line contributes the recipe's own cached
// total and an ingredient line contributes the cheapest price per base unit
// of that ingredient (quantity is expressed in base units). It is correlated
// with the products row being updated, aliased as p.
const priceExpr = `ROUND(COALESCE((
	SELECT SUM(
		CASE pi.line_type
			WHEN 'recipe' THEN COALESCE(r.total_price, 0) / NULLIF(r.serving_size, 0) * pi.quantity
			WHEN 'ingredient' THEN
				CASE WHEN lu.unit_type = iu.unit_type
				THEN COALESCE(iup.price_per_base_unit, 0) * pi.quantity * lu.base_multiplier
				ELSE 0 END
		END
	)
	FROM product_items pi
	LEFT JOIN recipes r ON r.id = pi.recipe_id
	LEFT JOIN units lu ON lu.id = pi.unit_id
	LEFT JOIN ingredients ing ON ing.id = pi.ingredient_id
	LEFT JOIN units iu ON iu.id = ing.unit_id
	LEFT JOIN ingredient_unit_prices iup
	  ON iup.ingredient_id = ing.id
	 AND iup.unit_type = iu.unit_type
	WHERE pi.product_id = p.id
), 0), 2)`

// recalculateSQL refreshes the price of every product that references one of
// the given ingredients or one of the recipes affected by the seed recipes
// ($1 seeds, $2 ingredients).
const recalculateSQL = `WITH RECURSIVE ` + cost.AffectedCTE + `,
targets AS (
	SELECT DISTINCT pi.product_id AS id
	FROM product_items pi
	WHERE pi.recipe_id IN (SELECT id FROM affected)
	   OR pi.ingredient_id = ANY($2::int[])
)
UPDATE products p
SET price = ` + priceExpr + `
WHERE p.id IN (SELECT id FROM targets)`

// recalculateProductsSQL refreshes the price of an explicit set of products.
// It is the only way to reach a product whose lines were just deleted (a
// recipe removal cascades its product lines away, so the product can no
// longer be found through its items).
const recalculateProductsSQL = `UPDATE products p
SET price = ` + priceExpr + `
WHERE p.id = ANY($1::int[])`

// Recalculate refreshes products.price for the products that reference any of
// the given ingredients or any recipe reachable from the given recipe seeds.
// An empty seed list is a no-op, which lets callers skip the query when the
// write cannot change a price.
func Recalculate(ctx context.Context, q Querier, ingredientIDs, recipeSeedIDs []int) error {
	if len(ingredientIDs) == 0 && len(recipeSeedIDs) == 0 {
		return nil
	}
	if _, err := q.Exec(ctx, recalculateSQL, recipeSeedIDs, ingredientIDs); err != nil {
		return err
	}
	return nil
}

// RecalculateProducts refreshes products.price for an explicit set of
// products. An empty list is a no-op.
func RecalculateProducts(ctx context.Context, q Querier, productIDs []int) error {
	if len(productIDs) == 0 {
		return nil
	}
	if _, err := q.Exec(ctx, recalculateProductsSQL, productIDs); err != nil {
		return err
	}
	return nil
}
