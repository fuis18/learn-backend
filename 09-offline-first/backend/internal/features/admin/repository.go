package admin

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"offline-first/internal/platform/apperr"
	"offline-first/internal/platform/cost"
	"offline-first/internal/platform/db"
	"offline-first/internal/platform/price"
)

// supplierCreate is one new supplier with the offers nested in its import
// row. supplierExisting targets an existing supplier and only adds offers.
type supplierCreate struct {
	Input  SupplierInput
	Offers []SupplierOfferInput
}

type supplierExisting struct {
	ID     int64
	Offers []SupplierOfferInput
}

type ingredientUnit struct {
	UnitID   int
	UnitType string
}

// Repository is the persistence surface for the admin slice: the sale
// report review queue and the suppliers CRUD. It is the only file of
// the slice that knows pgx, SQL and PostgreSQL error codes; it never sees
// net/http.
type Repository struct {
	pool db.PgxPool
}

func NewRepository(pool db.PgxPool) *Repository {
	return &Repository{pool: pool}
}

// ---------------------------------------------------------------------------
// Suppliers
// ---------------------------------------------------------------------------

// ListSuppliers returns every supplier ordered by id. The admin subdomain
// is the only consumer and the dataset is small, so a plain SELECT is
// enough; pagination can come later.
func (r *Repository) ListSuppliers(ctx context.Context) ([]Supplier, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT id, name, contact_email, phone
                 FROM suppliers
                 ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]Supplier, 0)
	for rows.Next() {
		var s Supplier
		if err := rows.Scan(&s.ID, &s.Name, &s.ContactEmail, &s.Phone); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// GetSupplier returns one supplier with the number of inventory packages
// it sells, or a KindNotFound.
func (r *Repository) GetSupplier(ctx context.Context, id int) (SupplierDetail, error) {
	var d SupplierDetail
	err := r.pool.QueryRow(ctx,
		`SELECT s.id, s.name, s.contact_email, s.phone,
                        (SELECT COUNT(*) FROM inventory i WHERE i.supplier_id = s.id)
                 FROM suppliers s
                 WHERE s.id = $1`, id).
		Scan(&d.ID, &d.Name, &d.ContactEmail, &d.Phone, &d.ItemCount)
	if errors.Is(err, pgx.ErrNoRows) {
		return SupplierDetail{}, apperr.NotFound("supplier not found")
	}
	if err != nil {
		return SupplierDetail{}, apperr.Internal("get supplier", err)
	}
	return d, nil
}

// supplierRowQuerier is the part of the pool and of a transaction that
// inserts a single row, so CreateSupplier and BulkImportSuppliers share one
// INSERT.
type supplierRowQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func insertSupplier(ctx context.Context, q supplierRowQuerier, in SupplierInput) (Supplier, error) {
	var s Supplier
	err := q.QueryRow(ctx,
		`INSERT INTO suppliers (name, contact_email, phone)
                 VALUES ($1, $2, $3)
                 RETURNING id, name, contact_email, phone`,
		in.Name, in.ContactEmail, in.Phone).
		Scan(&s.ID, &s.Name, &s.ContactEmail, &s.Phone)
	if err != nil {
		return Supplier{}, err
	}
	return s, nil
}

// CreateSupplier inserts a new supplier and returns the public row.
func (r *Repository) CreateSupplier(ctx context.Context, in SupplierInput) (Supplier, error) {
	return insertSupplier(ctx, r.pool, in)
}

// SupplierIDs returns which of the given supplier ids exist.
func (r *Repository) SupplierIDs(ctx context.Context, ids []int64) (map[int64]bool, error) {
	out := make(map[int64]bool, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := r.pool.Query(ctx, `SELECT id FROM suppliers WHERE id = ANY($1::bigint[])`, ids)
	if err != nil {
		return nil, apperr.Internal("check suppliers", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, apperr.Internal("scan supplier id", err)
		}
		out[id] = true
	}
	if err := rows.Err(); err != nil {
		return nil, apperr.Internal("iterate supplier ids", err)
	}
	return out, nil
}

// SupplierNames returns every stored supplier keyed by its lowercased,
// trimmed name, so the import can detect duplicate names.
func (r *Repository) SupplierNames(ctx context.Context) (map[string]int64, error) {
	rows, err := r.pool.Query(ctx, `SELECT id, name FROM suppliers`)
	if err != nil {
		return nil, apperr.Internal("list supplier names", err)
	}
	defer rows.Close()
	out := make(map[string]int64)
	for rows.Next() {
		var id int64
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, apperr.Internal("scan supplier name", err)
		}
		out[strings.ToLower(strings.TrimSpace(name))] = id
	}
	if err := rows.Err(); err != nil {
		return nil, apperr.Internal("iterate supplier names", err)
	}
	return out, nil
}

// IngredientUnits returns the default unit and unit type of the given
// ingredients, keyed by ingredient id.
func (r *Repository) IngredientUnits(ctx context.Context, ids []int) (map[int]ingredientUnit, error) {
	out := make(map[int]ingredientUnit, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := r.pool.Query(ctx, `
		SELECT ing.id, ing.unit_id, u.unit_type
		FROM ingredients ing
		JOIN units u ON u.id = ing.unit_id
		WHERE ing.id = ANY($1::int[])`, ids)
	if err != nil {
		return nil, apperr.Internal("check ingredient units", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id int
		var iu ingredientUnit
		if err := rows.Scan(&id, &iu.UnitID, &iu.UnitType); err != nil {
			return nil, apperr.Internal("scan ingredient unit", err)
		}
		out[id] = iu
	}
	if err := rows.Err(); err != nil {
		return nil, apperr.Internal("iterate ingredient units", err)
	}
	return out, nil
}

// UnitTypes returns unit id → unit_type for the given ids.
func (r *Repository) UnitTypes(ctx context.Context, ids []int) (map[int]string, error) {
	out := make(map[int]string, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := r.pool.Query(ctx, `SELECT id, unit_type FROM units WHERE id = ANY($1::int[])`, ids)
	if err != nil {
		return nil, apperr.Internal("check units", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id int
		var unitType string
		if err := rows.Scan(&id, &unitType); err != nil {
			return nil, apperr.Internal("scan unit type", err)
		}
		out[id] = unitType
	}
	if err := rows.Err(); err != nil {
		return nil, apperr.Internal("iterate unit types", err)
	}
	return out, nil
}

// BulkImportSuppliers creates the suppliers and every offer in a single
// transaction. Adding an offer can change the cheapest price of an
// ingredient, so the recipe and product caches are refreshed before commit.
func (r *Repository) BulkImportSuppliers(ctx context.Context, creates []supplierCreate, existing []supplierExisting) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return apperr.Internal("begin supplier import", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	touched := make([]int, 0, len(creates)+len(existing))
	for _, c := range creates {
		created, err := insertSupplier(ctx, tx, c.Input)
		if err != nil {
			return apperr.Internal("create supplier", err)
		}
		for _, offer := range c.Offers {
			if err := insertOffer(ctx, tx, created.ID, offer); err != nil {
				return err
			}
			touched = appendUnique(touched, offer.IngredientID)
		}
	}
	for _, e := range existing {
		for _, offer := range e.Offers {
			if err := insertOffer(ctx, tx, e.ID, offer); err != nil {
				return err
			}
			touched = appendUnique(touched, offer.IngredientID)
		}
	}

	if len(touched) > 0 {
		if err := recalculateForIngredients(ctx, tx, touched); err != nil {
			return err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return apperr.Internal("commit supplier import", err)
	}
	return nil
}

func insertOffer(ctx context.Context, tx pgx.Tx, supplierID int64, offer SupplierOfferInput) error {
	_, err := tx.Exec(ctx,
		`INSERT INTO inventory (price, ingredient_id, package_quantity, unit_id, supplier_id)
		 VALUES ($1, $2, $3, $4, $5)`,
		offer.Price, offer.IngredientID, offer.PackageQuantity, offer.UnitID, supplierID)
	if db.IsForeignKeyViolation(err) {
		return apperr.Invalid("ingredient, supplier or unit not found")
	}
	if err != nil {
		return apperr.Internal("create inventory item", err)
	}
	return nil
}

// recalculateForIngredients refreshes the cached recipe totals and product
// prices that depend on any of the given ingredients.
func recalculateForIngredients(ctx context.Context, tx pgx.Tx, ingredientIDs []int) error {
	rows, err := tx.Query(ctx,
		`SELECT DISTINCT recipe_id
		 FROM recipe_ingredients
		 WHERE ingredient_id = ANY($1::int[])`, ingredientIDs)
	if err != nil {
		return apperr.Internal("find recipes using ingredients", err)
	}
	defer rows.Close()
	seeds := make([]int, 0)
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return apperr.Internal("scan recipe using ingredient", err)
		}
		seeds = append(seeds, id)
	}
	if err := rows.Err(); err != nil {
		return apperr.Internal("iterate recipes using ingredients", err)
	}
	if err := cost.RecalculateFromSeeds(ctx, tx, seeds); err != nil {
		return apperr.Internal("recalculate recipe totals", err)
	}
	if err := price.Recalculate(ctx, tx, ingredientIDs, seeds); err != nil {
		return apperr.Internal("recalculate product prices", err)
	}
	return nil
}

// UpdateSupplier applies a full edit (the form always sends every field)
// and returns the row after the update.
func (r *Repository) UpdateSupplier(ctx context.Context, id int, in SupplierInput) (Supplier, error) {
	var s Supplier
	err := r.pool.QueryRow(ctx,
		`UPDATE suppliers SET name = $1, contact_email = $2, phone = $3
                 WHERE id = $4
                 RETURNING id, name, contact_email, phone`,
		in.Name, in.ContactEmail, in.Phone, id).
		Scan(&s.ID, &s.Name, &s.ContactEmail, &s.Phone)
	if errors.Is(err, pgx.ErrNoRows) {
		return Supplier{}, apperr.NotFound("supplier not found")
	}
	if err != nil {
		return Supplier{}, apperr.Internal("update supplier", err)
	}
	return s, nil
}

// DeleteSupplier removes a supplier. Their inventory packages go away with
// it (ON DELETE CASCADE in 005), so the recipes and products that depended
// on those offers are recalculated in the same transaction before the
// commit.
func (r *Repository) DeleteSupplier(ctx context.Context, id int) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return apperr.Internal("begin supplier delete", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// The offers of the supplier are read before the delete: both the
	// recipes and the products that costed through them need the seeds.
	ingredientIDs, err := ingredientIDsBySupplier(ctx, tx, id)
	if err != nil {
		return err
	}
	seeds, err := recipeSeedsBySupplier(ctx, tx, id)
	if err != nil {
		return err
	}

	tag, err := tx.Exec(ctx, `DELETE FROM suppliers WHERE id = $1`, id)
	if err != nil {
		return apperr.Internal("delete supplier", err)
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("supplier not found")
	}

	if err := cost.RecalculateFromSeeds(ctx, tx, seeds); err != nil {
		return apperr.Internal("recalculate recipe totals", err)
	}
	if err := price.Recalculate(ctx, tx, ingredientIDs, seeds); err != nil {
		return apperr.Internal("recalculate product prices", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return apperr.Internal("commit supplier delete", err)
	}
	return nil
}

// ingredientIDsBySupplier returns the ingredients whose price could depend
// on an offer of the given supplier.
func ingredientIDsBySupplier(ctx context.Context, tx pgx.Tx, supplierID int) ([]int, error) {
	rows, err := tx.Query(ctx,
		`SELECT DISTINCT ingredient_id FROM inventory WHERE supplier_id = $1`, supplierID)
	if err != nil {
		return nil, apperr.Internal("find ingredients sold by supplier", err)
	}
	defer rows.Close()

	ids := make([]int, 0)
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return nil, apperr.Internal("scan ingredient sold by supplier", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, apperr.Internal("iterate ingredients sold by supplier", err)
	}
	return ids, nil
}

// recipeSeedsBySupplier returns the recipes whose direct cost depends on an
// offer of the given supplier.
func recipeSeedsBySupplier(ctx context.Context, tx pgx.Tx, supplierID int) ([]int, error) {
	rows, err := tx.Query(ctx,
		`SELECT DISTINCT ri.recipe_id
                 FROM recipe_ingredients ri
                 JOIN inventory i ON i.ingredient_id = ri.ingredient_id
                 WHERE i.supplier_id = $1`, supplierID)
	if err != nil {
		return nil, apperr.Internal("find recipes sold by supplier", err)
	}
	defer rows.Close()

	ids := make([]int, 0)
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return nil, apperr.Internal("scan recipe sold by supplier", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, apperr.Internal("iterate recipes sold by supplier", err)
	}
	return ids, nil
}

// ---------------------------------------------------------------------------
// Sale reports (the admin review queue)
// ---------------------------------------------------------------------------

// ListReportedSales returns every reported sale with its reason and
// status, newest report first (the queue is small: no pagination). Date
// and ReportedAt are rendered in UTC without a timezone suffix, the
// format the frontend appends "Z" to.
func (r *Repository) ListReportedSales(ctx context.Context) ([]SaleReportItem, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT s.id,
                        to_char(s.date, 'YYYY-MM-DD"T"HH24:MI:SS'),
                        s.total, sr.reason, sr.status,
                        to_char(sr.reported_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS')
                 FROM sale_reports sr
                 JOIN sales s ON s.id = sr.sale_id
                 ORDER BY sr.reported_at DESC, s.id DESC`)
	if err != nil {
		return nil, apperr.Internal("list reported sales", err)
	}
	defer rows.Close()

	out := make([]SaleReportItem, 0)
	for rows.Next() {
		var it SaleReportItem
		if err := rows.Scan(&it.SaleID, &it.Date, &it.Total,
			&it.Reason, &it.Status, &it.ReportedAt); err != nil {
			return nil, apperr.Internal("scan reported sale", err)
		}
		out = append(out, it)
	}
	if err := rows.Err(); err != nil {
		return nil, apperr.Internal("iterate reported sales", err)
	}
	return out, nil
}

// GetReportStatus returns the review status of a sale's report, or a
// KindNotFound when the sale was never reported.
func (r *Repository) GetReportStatus(ctx context.Context, saleID int) (string, error) {
	var status string
	err := r.pool.QueryRow(ctx,
		`SELECT status FROM sale_reports WHERE sale_id = $1`, saleID).
		Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", apperr.NotFound("report not found")
	}
	if err != nil {
		return "", apperr.Internal("get sale report status", err)
	}
	return status, nil
}

// ApproveReport marks a report as approved. The service checks the
// current status first; the RowsAffected guard covers the race where the
// report is cancelled between the two statements.
func (r *Repository) ApproveReport(ctx context.Context, saleID int) error {
	tag, err := r.pool.Exec(ctx,
		`UPDATE sale_reports SET status = 'approved' WHERE sale_id = $1`, saleID)
	if err != nil {
		return apperr.Internal("approve sale report", err)
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("report not found")
	}
	return nil
}

// CancelReport removes the report of a sale (un-flags it, putting it back
// into the sales total); nobody reported is a KindNotFound.
func (r *Repository) CancelReport(ctx context.Context, saleID int) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM sale_reports WHERE sale_id = $1`, saleID)
	if err != nil {
		return apperr.Internal("cancel sale report", err)
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("report not found")
	}
	return nil
}
