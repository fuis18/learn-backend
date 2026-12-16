package unit

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"offline-first/internal/platform/apperr"
	"offline-first/internal/platform/cost"
	"offline-first/internal/platform/db"
	"offline-first/internal/platform/price"
)

// columns is reused by every SELECT/RETURNING to keep scans in sync.
const columns = "id, name, abbreviation, base_multiplier, unit_type, is_primary"

// Repository reads and writes the units table. It is the only file of the
// slice that knows pgx, SQL and PostgreSQL error codes.
type Repository struct {
	pool *pgxpool.Pool
}

// NewRepository binds the repository to the shared connection pool.
func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

// List returns every unit, ordered by id.
func (r *Repository) List(ctx context.Context) ([]Unit, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+columns+` FROM units ORDER BY id`)
	if err != nil {
		return nil, apperr.Internal("list units", err)
	}
	defer rows.Close()

	units := make([]Unit, 0) // [] instead of null in JSON
	for rows.Next() {
		var u Unit
		if err := rows.Scan(&u.ID, &u.Name, &u.Abbreviation, &u.BaseMultiplier, &u.UnitType, &u.IsPrimary); err != nil {
			return nil, apperr.Internal("scan unit", err)
		}
		units = append(units, u)
	}
	if err := rows.Err(); err != nil {
		return nil, apperr.Internal("iterate units", err)
	}
	return units, nil
}

// Get returns one unit by id, or a KindNotFound error.
func (r *Repository) Get(ctx context.Context, id int) (Unit, error) {
	var u Unit
	err := r.pool.QueryRow(ctx,
		`SELECT `+columns+` FROM units WHERE id = $1`, id).
		Scan(&u.ID, &u.Name, &u.Abbreviation, &u.BaseMultiplier, &u.UnitType, &u.IsPrimary)
	if errors.Is(err, pgx.ErrNoRows) {
		return Unit{}, apperr.NotFound("unit not found")
	}
	if err != nil {
		return Unit{}, apperr.Internal("get unit", err)
	}
	return u, nil
}

// InUse reports whether an inventory package, an ingredient or a recipe
// ingredient references the unit.
func (r *Repository) InUse(ctx context.Context, id int) (bool, error) {
	var used bool
	err := r.pool.QueryRow(ctx, `SELECT
                EXISTS(SELECT 1 FROM inventory WHERE unit_id = $1)
                OR EXISTS(SELECT 1 FROM ingredients WHERE unit_id = $1)
                OR EXISTS(SELECT 1 FROM recipe_ingredients WHERE unit_id = $1)`, id).
		Scan(&used)
	if err != nil {
		return false, apperr.Internal("check unit usage", err)
	}
	return used, nil
}

// Create inserts a unit and returns the persisted row.
func (r *Repository) Create(ctx context.Context, in Unit) (Unit, error) {
	var u Unit
	err := r.pool.QueryRow(ctx,
		`INSERT INTO units (name, abbreviation, base_multiplier, unit_type, is_primary)
                 VALUES ($1, $2, $3, $4, $5)
                 RETURNING `+columns,
		in.Name, in.Abbreviation, in.BaseMultiplier, in.UnitType, in.IsPrimary).
		Scan(&u.ID, &u.Name, &u.Abbreviation, &u.BaseMultiplier, &u.UnitType, &u.IsPrimary)
	if constraint, ok := db.IsUniqueViolation(err); ok {
		switch constraint {
		case "units_abbreviation_key":
			return Unit{}, apperr.Conflict("abbreviation already exists")
		case "units_primary_per_type_key":
			return Unit{}, apperr.Conflict("a primary unit already exists for this type")
		}
	}
	if err != nil {
		return Unit{}, apperr.Internal("create unit", err)
	}
	return u, nil
}

// Update applies the SET clause built from patch (already validated by the
// service) and returns the resulting row.
//
// It runs in a transaction because a base_multiplier change alters every
// recipe cost that converts through this unit: the cached recipe totals are
// recalculated before the commit.
func (r *Repository) Update(ctx context.Context, id int, patch UnitPatch) (Unit, error) {
	set := make([]string, 0, 4)
	args := make([]any, 0, 5)

	if v := patch.Name; v != nil {
		args = append(args, *v)
		set = append(set, fmt.Sprintf("name = $%d", len(args)))
	}
	if v := patch.Abbreviation; v != nil {
		args = append(args, *v)
		set = append(set, fmt.Sprintf("abbreviation = $%d", len(args)))
	}
	if v := patch.BaseMultiplier; v != nil {
		args = append(args, *v)
		set = append(set, fmt.Sprintf("base_multiplier = $%d", len(args)))
	}
	if v := patch.UnitType; v != nil {
		args = append(args, *v)
		set = append(set, fmt.Sprintf("unit_type = $%d", len(args)))
	}

	if len(set) == 0 {
		return Unit{}, apperr.Invalid("no fields to update")
	}

	args = append(args, id)
	query := fmt.Sprintf(`UPDATE units SET %s WHERE id = $%d RETURNING %s`,
		strings.Join(set, ", "), len(args), columns)

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Unit{}, apperr.Internal("begin unit update", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var u Unit
	err = tx.QueryRow(ctx, query, args...).
		Scan(&u.ID, &u.Name, &u.Abbreviation, &u.BaseMultiplier, &u.UnitType, &u.IsPrimary)
	if constraint, ok := db.IsUniqueViolation(err); ok && constraint == "units_abbreviation_key" {
		return Unit{}, apperr.Conflict("abbreviation already exists")
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return Unit{}, apperr.NotFound("unit not found")
	}
	if err != nil {
		return Unit{}, apperr.Internal("update unit", err)
	}

	if patch.BaseMultiplier != nil {
		seeds, err := recipeSeedsByUnit(ctx, tx, id)
		if err != nil {
			return Unit{}, err
		}
		if err := cost.RecalculateFromSeeds(ctx, tx, seeds); err != nil {
			return Unit{}, apperr.Internal("recalculate recipe totals", err)
		}
		ingredients, err := ingredientSeedsByUnit(ctx, tx, id)
		if err != nil {
			return Unit{}, err
		}
		if err := price.Recalculate(ctx, tx, ingredients, seeds); err != nil {
			return Unit{}, apperr.Internal("recalculate product prices", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return Unit{}, apperr.Internal("commit unit update", err)
	}
	return u, nil
}

// recipeSeedsByUnit returns the recipes whose conversion depends on the given
// unit: the recipe line unit, the ingredient's base unit or the unit of an
// inventory package. The cost helper expands them to their ancestors.
func recipeSeedsByUnit(ctx context.Context, tx pgx.Tx, unitID int) ([]int, error) {
	rows, err := tx.Query(ctx,
		`SELECT DISTINCT ri.recipe_id
                 FROM recipe_ingredients ri
                 LEFT JOIN ingredients ing ON ing.id = ri.ingredient_id
                 LEFT JOIN inventory i ON i.ingredient_id = ing.id
                 WHERE ri.unit_id = $1 OR ing.unit_id = $1 OR i.unit_id = $1`, unitID)
	if err != nil {
		return nil, apperr.Internal("find recipes using unit", err)
	}
	defer rows.Close()

	ids := make([]int, 0)
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return nil, apperr.Internal("scan recipe using unit", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, apperr.Internal("iterate recipes using unit", err)
	}
	return ids, nil
}

// ingredientSeedsByUnit returns the ingredients whose price depends on the
// given unit: the ones measured in it and the ones with a package in it.
func ingredientSeedsByUnit(ctx context.Context, tx pgx.Tx, unitID int) ([]int, error) {
	rows, err := tx.Query(ctx,
		`SELECT id FROM ingredients WHERE unit_id = $1
                 UNION
                 SELECT DISTINCT ingredient_id FROM inventory WHERE unit_id = $1`, unitID)
	if err != nil {
		return nil, apperr.Internal("find ingredients using unit", err)
	}
	defer rows.Close()

	ids := make([]int, 0)
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return nil, apperr.Internal("scan ingredient using unit", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, apperr.Internal("iterate ingredients using unit", err)
	}
	return ids, nil
}

// Delete removes a unit. A unit referenced by an inventory package, an
// ingredient or a recipe line is a KindConflict; an id nobody has is a
// KindNotFound.
func (r *Repository) Delete(ctx context.Context, id int) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM units WHERE id = $1`, id)
	if db.IsForeignKeyViolation(err) {
		return apperr.Conflict("unit is in use")
	}
	if err != nil {
		return apperr.Internal("delete unit", err)
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("unit not found")
	}
	return nil
}
