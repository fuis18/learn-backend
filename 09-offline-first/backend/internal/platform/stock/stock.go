// Package stock keeps ingredients.stock in sync with the sales.
//
// A sale consumes ingredients: every bundle sold expands to the raw items of
// its lines, recipe lines expand recursively through their subrecipes, and
// each amount lands on ingredients.stock in the ingredient's base unit. The
// same expansion runs in reverse when a sale is deleted, so the stock comes
// back.
//
// Both directions run in the transaction of the sale: a sale that cannot be
// paid for in stock is rejected as a whole (KindConflict), and a deleted sale
// restores exactly what its lines consumed.
package stock

import (
	"context"
	"fmt"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"offline-first/internal/platform/apperr"
)

// Line is one product line of a sale: how many bundles of that product were
// sold.
type Line struct {
	ProductID int
	Quantity  int
}

// Querier is the narrow SQL surface needed by the stock movements. Both
// *pgxpool.Pool and pgx.Tx implement it, which lets callers run the movement
// inside the same transaction as the sale it belongs to.
type Querier interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// demandSQL expands the sold bundles into the ingredients they consume.
//
// sold_lines scales every product line by the number of bundles sold.
// occurrences walks the subrecipe graph downward (path array guards cycles).
// For recipe lines the line quantity means PORCIONES, so each occurrence is
// scaled by (line.quantity / recipe.serving_size) * sold_qty. recipe_usage
// converts each recipe ingredient to the ingredient's base unit — a line whose
// unit type does not match the ingredient's contributes nothing (same rule as
// the cost/price caches). product_usage covers direct ingredient lines and
// converts through the line's own unit_id.
const demandSQL = `
WITH RECURSIVE
sold_lines AS (
	SELECT
		pi.line_type,
		pi.recipe_id,
		pi.ingredient_id,
		pi.unit_id,
		pi.quantity,
		pi.quantity * sold.qty AS amount,
		sold.qty AS sold_qty
	FROM product_items pi
	JOIN unnest($1::int[], $2::int[]) AS sold(product_id, qty)
	  ON sold.product_id = pi.product_id
),
occurrences AS (
	SELECT
		sl.recipe_id AS id,
		(sl.quantity / NULLIF(r.serving_size, 0)) * sl.sold_qty AS qty,
		ARRAY[sl.recipe_id] AS path
	FROM sold_lines sl
	JOIN recipes r ON r.id = sl.recipe_id
	WHERE sl.line_type = 'recipe' AND sl.recipe_id IS NOT NULL

	UNION ALL

	SELECT step.sub_recipe_id, occ.qty, occ.path || step.sub_recipe_id
	FROM occurrences occ
	JOIN recipe_steps step
	  ON step.recipe_id = occ.id
	 AND step.type = 'subrecipe'
	 AND step.sub_recipe_id IS NOT NULL
	WHERE NOT step.sub_recipe_id = ANY(occ.path)
),
recipe_usage AS (
	SELECT
		ri.ingredient_id,
		SUM(ri.quantity * recipe_unit.base_multiplier * occ.qty) AS amount
	FROM occurrences occ
	JOIN recipe_ingredients ri ON ri.recipe_id = occ.id
	JOIN units recipe_unit ON recipe_unit.id = ri.unit_id
	JOIN ingredients ing ON ing.id = ri.ingredient_id
	JOIN units ingredient_unit ON ingredient_unit.id = ing.unit_id
	WHERE recipe_unit.unit_type = ingredient_unit.unit_type
	GROUP BY ri.ingredient_id
),
product_usage AS (
	SELECT sl.ingredient_id, SUM(sl.amount * lu.base_multiplier) AS amount
	FROM sold_lines sl
	JOIN units lu ON lu.id = sl.unit_id
	JOIN ingredients ing ON ing.id = sl.ingredient_id
	JOIN units iu ON iu.id = ing.unit_id
	WHERE sl.line_type = 'ingredient' AND sl.ingredient_id IS NOT NULL
	  AND lu.unit_type = iu.unit_type
	GROUP BY sl.ingredient_id
),
usage AS (
	SELECT ingredient_id, amount FROM recipe_usage

	UNION ALL

	SELECT ingredient_id, amount FROM product_usage
)
SELECT ingredient_id, SUM(amount) AS amount
FROM usage
GROUP BY ingredient_id
ORDER BY ingredient_id
`

// lockSQL reads the demanded ingredients and locks them for the rest of the
// transaction. The ORDER BY fixes the lock order, so two sales that overlap
// in ingredients always take the rows in the same sequence and cannot
// deadlock against each other.
const lockSQL = `
SELECT ing.id, ing.name, ing.stock, u.abbreviation
FROM ingredients ing
JOIN units u ON u.id = ing.unit_id
WHERE ing.id = ANY($1::int[])
ORDER BY ing.id
FOR UPDATE OF ing
`

// changeSQL applies a signed delta to the stock of one ingredient.
const changeSQL = `UPDATE ingredients SET stock = stock + $2 WHERE id = $1`

// ingredient is one locked row of the stock table, in base units.
type ingredient struct {
	ID           int
	Name         string
	Stock        float64
	Abbreviation string
}

// Demand returns how much of each ingredient (in its base unit) the given
// product lines consume. It is the shared expansion behind Reserve and
// Release; an empty line list is an empty map.
func Demand(ctx context.Context, q Querier, lines []Line) (map[int]float64, error) {
	demand := make(map[int]float64)
	if len(lines) == 0 {
		return demand, nil
	}

	ids := make([]int, 0, len(lines))
	qtys := make([]int, 0, len(lines))
	for _, line := range lines {
		if line.Quantity <= 0 {
			continue
		}
		ids = append(ids, line.ProductID)
		qtys = append(qtys, line.Quantity)
	}
	if len(ids) == 0 {
		return demand, nil
	}

	rows, err := q.Query(ctx, demandSQL, ids, qtys)
	if err != nil {
		return nil, apperr.Internal("compute stock demand", err)
	}
	defer rows.Close()

	for rows.Next() {
		var id int
		var amount float64
		if err := rows.Scan(&id, &amount); err != nil {
			return nil, apperr.Internal("scan stock demand", err)
		}
		demand[id] = amount
	}
	if err := rows.Err(); err != nil {
		return nil, apperr.Internal("iterate stock demand", err)
	}
	return demand, nil
}

// Reserve subtracts what the lines consume from ingredients.stock. The rows
// are locked first and checked afterwards, so a concurrent sale cannot spend
// the same stock twice; a shortage is a KindConflict naming the ingredient
// and the caller rolls its transaction back, leaving no partial sale.
func Reserve(ctx context.Context, q Querier, lines []Line) error {
	return move(ctx, q, lines, -1)
}

// Release adds back what the lines consume, using the catalog as it is now:
// a sale deleted after its product was edited restores the current cost of
// that product, not a snapshot of the original one.
func Release(ctx context.Context, q Querier, lines []Line) error {
	return move(ctx, q, lines, +1)
}

// move is the shared body of Reserve and Release: expand the demand, lock the
// ingredients in a stable order, check the direction that can fail (only a
// reserve can run out) and apply the signed delta.
func move(ctx context.Context, q Querier, lines []Line, sign float64) error {
	demand, err := Demand(ctx, q, lines)
	if err != nil {
		return err
	}
	if len(demand) == 0 {
		return nil
	}

	ids := make([]int, 0, len(demand))
	for id := range demand {
		ids = append(ids, id)
	}

	rows, err := q.Query(ctx, lockSQL, ids)
	if err != nil {
		return apperr.Internal("lock ingredients", err)
	}
	locked := make([]ingredient, 0, len(ids))
	for rows.Next() {
		var ing ingredient
		if err := rows.Scan(&ing.ID, &ing.Name, &ing.Stock, &ing.Abbreviation); err != nil {
			rows.Close()
			return apperr.Internal("scan ingredient stock", err)
		}
		locked = append(locked, ing)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return apperr.Internal("iterate ingredient stock", err)
	}
	if len(locked) != len(ids) {
		return apperr.Internal("an ingredient of the sale no longer exists",
			fmt.Errorf("%d demanded, %d locked", len(ids), len(locked)))
	}

	if sign < 0 {
		for _, ing := range locked {
			needed := demand[ing.ID]
			if ing.Stock < needed {
				return apperr.Conflict(shortage(ing, needed))
			}
		}
	}

	for _, ing := range locked {
		if _, err := q.Exec(ctx, changeSQL, ing.ID, sign*demand[ing.ID]); err != nil {
			return apperr.Internal("update ingredient stock", err)
		}
	}
	return nil
}

// shortage is the 409 message: which ingredient, what is left and what the
// sale needs, both in the ingredient's own unit.
func shortage(ing ingredient, needed float64) string {
	return fmt.Sprintf("insufficient stock for %q: %s %s available, %s %s needed",
		ing.Name,
		format(ing.Stock), ing.Abbreviation,
		format(needed), ing.Abbreviation,
	)
}

// format renders a base-unit amount without trailing zeros: stock is stored
// with four decimals, but "500 g" reads better than "500.0000 g".
func format(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}
