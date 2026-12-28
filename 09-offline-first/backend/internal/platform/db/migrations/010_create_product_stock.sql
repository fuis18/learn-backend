-- Denormalized products.stock: how many units of a product can be made from
-- the current ingredient stock. Written by trigger, read as a plain column.
-- A line quantity means portions (recipes) or base units (ingredients), and
-- per-portion recipe cost is total_price / serving_size. Stock IS floored:
-- products.stock is INTEGER, and the FLOOR keeps the rounding direction (a
-- plain cast would round half away from zero, so 12.5 would become 13).
-- Validation still works with the exact fractional demand on ingredients.
CREATE OR REPLACE VIEW product_stock AS
WITH RECURSIVE
-- Expand recipe lines into every recipe occurrence they reach, dividing by
-- serving_size once per root recipe (one line = that many portions).
occurrences AS (
	SELECT
		pi.product_id,
		pi.id AS line_id,
		pi.recipe_id,
		pi.quantity / NULLIF(r.serving_size, 0) AS portion_factor,
		ARRAY[pi.recipe_id] AS path
	FROM product_items pi
	JOIN recipes r ON r.id = pi.recipe_id
	WHERE pi.line_type = 'recipe'

	UNION ALL

	SELECT
		o.product_id,
		o.line_id,
		rs.sub_recipe_id,
		o.portion_factor,
		o.path || rs.sub_recipe_id
	FROM occurrences o
	JOIN recipe_steps rs
	  ON rs.recipe_id = o.recipe_id
	 AND rs.type = 'subrecipe'
	 AND rs.sub_recipe_id IS NOT NULL
	WHERE NOT rs.sub_recipe_id = ANY(o.path)
),
-- Ingredient need coming from recipe lines (expanded by portion_factor).
recipe_need AS (
	SELECT
		o.product_id,
		ri.ingredient_id,
		SUM(
			o.portion_factor
			* ri.quantity
			* ru.base_multiplier
		) AS need
	FROM occurrences o
	JOIN recipe_ingredients ri ON ri.recipe_id = o.recipe_id
	JOIN units ru ON ru.id = ri.unit_id
	JOIN ingredients ing ON ing.id = ri.ingredient_id
	JOIN units iu ON iu.id = ing.unit_id
	WHERE ru.unit_type = iu.unit_type
	GROUP BY o.product_id, ri.ingredient_id
),
-- Ingredient need coming from direct ingredient lines, converted through the
-- line's unit (the UI picks a unit of the ingredient's type).
direct_need AS (
	SELECT
		pi.product_id,
		pi.ingredient_id,
		SUM(pi.quantity * lu.base_multiplier) AS need
	FROM product_items pi
	JOIN units lu ON lu.id = pi.unit_id
	JOIN ingredients ing ON ing.id = pi.ingredient_id
	JOIN units iu ON iu.id = ing.unit_id
	WHERE pi.line_type = 'ingredient'
	  AND lu.unit_type = iu.unit_type
	GROUP BY pi.product_id, pi.ingredient_id
),
need AS (
	SELECT product_id, ingredient_id, SUM(need) AS need
	FROM (
		SELECT * FROM recipe_need
		UNION ALL
		SELECT * FROM direct_need
	) all_need
	GROUP BY product_id, ingredient_id
)
SELECT
	p.id AS product_id,
	CASE
		WHEN bool_or(n.ingredient_id IS NOT NULL) = false THEN 0
		ELSE FLOOR(COALESCE(MIN(ing.stock / NULLIF(n.need, 0)), 0))
	END AS stock
FROM products p
LEFT JOIN need n ON n.product_id = p.id
LEFT JOIN ingredients ing ON ing.id = n.ingredient_id
GROUP BY p.id;

CREATE OR REPLACE FUNCTION refresh_product_stock()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
	UPDATE products p
	SET stock = COALESCE(v.stock, 0)
	FROM product_stock v
	WHERE v.product_id = p.id
	  AND p.stock IS DISTINCT FROM COALESCE(v.stock, 0);
	RETURN NULL;
END;
$$;

CREATE OR REPLACE TRIGGER products_stock_refresh_ingredients
AFTER INSERT OR UPDATE OR DELETE ON ingredients
FOR EACH STATEMENT EXECUTE FUNCTION refresh_product_stock();

CREATE OR REPLACE TRIGGER products_stock_refresh_units
AFTER INSERT OR UPDATE OR DELETE ON units
FOR EACH STATEMENT EXECUTE FUNCTION refresh_product_stock();

CREATE OR REPLACE TRIGGER products_stock_refresh_recipes
AFTER INSERT OR UPDATE OR DELETE ON recipes
FOR EACH STATEMENT EXECUTE FUNCTION refresh_product_stock();

CREATE OR REPLACE TRIGGER products_stock_refresh_recipe_ingredients
AFTER INSERT OR UPDATE OR DELETE ON recipe_ingredients
FOR EACH STATEMENT EXECUTE FUNCTION refresh_product_stock();

CREATE OR REPLACE TRIGGER products_stock_refresh_recipe_steps
AFTER INSERT OR UPDATE OR DELETE ON recipe_steps
FOR EACH STATEMENT EXECUTE FUNCTION refresh_product_stock();

CREATE OR REPLACE TRIGGER products_stock_refresh_product_items
AFTER INSERT OR UPDATE OR DELETE ON product_items
FOR EACH STATEMENT EXECUTE FUNCTION refresh_product_stock();
