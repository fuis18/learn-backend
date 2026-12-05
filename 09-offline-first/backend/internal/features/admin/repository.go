package admin

import (
        "context"
        "errors"

        "github.com/jackc/pgx/v5"
        "github.com/jackc/pgx/v5/pgxpool"

        "offline-first/internal/platform/apperr"
        "offline-first/internal/platform/cost"
)

// Repository is the persistence surface for the admin slice: the sale
// report review queue and the suppliers CRUD. It is the only file of
// the slice that knows pgx, SQL and PostgreSQL error codes; it never sees
// net/http.
type Repository struct {
        pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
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
                `SELECT id, name, contact_email, phone, created_at
                 FROM suppliers
                 ORDER BY id`)
        if err != nil {
                return nil, err
        }
        defer rows.Close()

        out := make([]Supplier, 0)
        for rows.Next() {
                var s Supplier
                if err := rows.Scan(&s.ID, &s.Name, &s.ContactEmail, &s.Phone, &s.CreatedAt); err != nil {
                        return nil, err
                }
                out = append(out, s)
        }
        return out, rows.Err()
}

// GetSupplier returns one supplier with the number of presentations
// referencing it, or a KindNotFound.
func (r *Repository) GetSupplier(ctx context.Context, id int) (SupplierDetail, error) {
        var d SupplierDetail
        err := r.pool.QueryRow(ctx,
                `SELECT s.id, s.name, s.contact_email, s.phone, s.created_at,
                        (SELECT COUNT(*) FROM presentations pr WHERE pr.supplier_id = s.id)
                 FROM suppliers s
                 WHERE s.id = $1`, id).
                Scan(&d.ID, &d.Name, &d.ContactEmail, &d.Phone, &d.CreatedAt, &d.ItemCount)
        if errors.Is(err, pgx.ErrNoRows) {
                return SupplierDetail{}, apperr.NotFound("supplier not found")
        }
        if err != nil {
                return SupplierDetail{}, apperr.Internal("get supplier", err)
        }
        return d, nil
}

// CreateSupplier inserts a new supplier and returns the public row.
func (r *Repository) CreateSupplier(ctx context.Context, in SupplierInput) (Supplier, error) {
        var s Supplier
        err := r.pool.QueryRow(ctx,
                `INSERT INTO suppliers (name, contact_email, phone)
                 VALUES ($1, $2, $3)
                 RETURNING id, name, contact_email, phone, created_at`,
                in.Name, in.ContactEmail, in.Phone).
                Scan(&s.ID, &s.Name, &s.ContactEmail, &s.Phone, &s.CreatedAt)
        if err != nil {
                return Supplier{}, err
        }
        return s, nil
}

// UpdateSupplier applies a full edit (the form always sends every field)
// and returns the row after the update.
func (r *Repository) UpdateSupplier(ctx context.Context, id int, in SupplierInput) (Supplier, error) {
        var s Supplier
        err := r.pool.QueryRow(ctx,
                `UPDATE suppliers SET name = $1, contact_email = $2, phone = $3
                 WHERE id = $4
                 RETURNING id, name, contact_email, phone, created_at`,
                in.Name, in.ContactEmail, in.Phone, id).
                Scan(&s.ID, &s.Name, &s.ContactEmail, &s.Phone, &s.CreatedAt)
        if errors.Is(err, pgx.ErrNoRows) {
                return Supplier{}, apperr.NotFound("supplier not found")
        }
        if err != nil {
                return Supplier{}, apperr.Internal("update supplier", err)
        }
        return s, nil
}

// DeleteSupplier removes a supplier. Their presentations go away with it
// (ON DELETE CASCADE in 004), so the recipes that costed their ingredients
// through those presentations are recalculated in the same transaction
// before the commit.
func (r *Repository) DeleteSupplier(ctx context.Context, id int) error {
        tx, err := r.pool.Begin(ctx)
        if err != nil {
                return apperr.Internal("begin supplier delete", err)
        }
        defer func() { _ = tx.Rollback(ctx) }()

        // Recipes whose ingredients the supplier sold: their chosen
        // presentation may be gone after the delete.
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

        if err := tx.Commit(ctx); err != nil {
                return apperr.Internal("commit supplier delete", err)
        }
        return nil
}

// recipeSeedsBySupplier returns the recipes whose direct cost depends on a
// presentation of the given supplier.
func recipeSeedsBySupplier(ctx context.Context, tx pgx.Tx, supplierID int) ([]int, error) {
        rows, err := tx.Query(ctx,
                `SELECT DISTINCT ri.recipe_id
                 FROM recipe_ingredients ri
                 JOIN presentations pr ON pr.ingredient_id = ri.ingredient_id
                 WHERE pr.supplier_id = $1`, supplierID)
        if err != nil {
                return nil, apperr.Internal("find recipes using supplier presentations", err)
        }
        defer rows.Close()

        ids := make([]int, 0)
        for rows.Next() {
                var id int
                if err := rows.Scan(&id); err != nil {
                        return nil, apperr.Internal("scan recipe using supplier presentation", err)
                }
                ids = append(ids, id)
        }
        if err := rows.Err(); err != nil {
                return nil, apperr.Internal("iterate recipes using supplier presentations", err)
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
