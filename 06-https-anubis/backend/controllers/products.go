package controllers

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"https-anubis/db"
	"https-anubis/logger"
	"https-anubis/models"
)

// productColumns is reused by every SELECT/RETURNING to keep scans in sync.
const productColumns = "id, code, name, price, stock"

// digitsOnly matches a barcode value (numeric content, leading zeros allowed).
var digitsOnly = regexp.MustCompile(`^[0-9]+$`)

// keepCodeSequenceAhead moves the fallback sequence past a manually entered
// code (best effort) so the next generated code cannot collide with it.
func keepCodeSequenceAhead(ctx context.Context, code string) {
	n, err := strconv.ParseInt(code, 10, 64)
	if err != nil {
		return // too big for int64: the sequence can never reach it
	}
	_, _ = db.Pool.Exec(ctx,
		`SELECT setval('products_code_seq', GREATEST((SELECT last_value FROM products_code_seq), $1))`,
		n)
}

// validateProduct returns an error message when the payload is not valid.
// code is optional: when empty the database generates it (sequence fallback).
func validateProduct(p models.Product) string {
	if p.Code != "" && !digitsOnly.MatchString(p.Code) {
		return "code must contain only digits"
	}
	if strings.TrimSpace(p.Name) == "" {
		return "name is required"
	}
	if p.Price < 0 {
		return "price must be >= 0"
	}
	if p.Stock < 0 {
		return "stock must be >= 0"
	}
	return ""
}

// nameTaken reports whether another product already uses this name
// (case-insensitive) so Create/Update can answer 409. excludeID skips the
// product being updated (a PATCH may keep its own name). The check lives in
// Go because the unique index that used to back it (products_name_lower_key)
// is no longer created by any migration.
func nameTaken(ctx context.Context, name string, excludeID *int) (bool, error) {
	query := `SELECT EXISTS(SELECT 1 FROM products WHERE lower(name) = lower($1)`
	args := []any{name}
	if excludeID != nil {
		query += ` AND id <> $2`
		args = append(args, *excludeID)
	}
	query += `)`

	var taken bool
	err := db.Pool.QueryRow(ctx, query, args...).Scan(&taken)
	return taken, err
}

// ListProducts returns products ordered by id. It also serves the lookup
// endpoints the frontend used to do client-side over the full list:
//
//	?code=123   → exact match on code (digits only)
//	?name=Coca  → exact match on name (case-insensitive)
//	?like=co    → products whose name contains "co" (LIKE, capped at 20)
//
// With no parameters it returns the whole list (the products table paginates
// client-side, so the list is small by design).
func ListProducts(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()

	where := make([]string, 0, 3)
	args := make([]any, 0, 3)
	limit := ""

	if code := q.Get("code"); code != "" {
		if !digitsOnly.MatchString(code) {
			writeJSON(w, http.StatusBadRequest,
				map[string]string{"error": "code must contain only digits"})
			return
		}
		args = append(args, code)
		where = append(where, fmt.Sprintf("code = $%d", len(args)))
	}
	if name := q.Get("name"); name != "" {
		args = append(args, name)
		where = append(where, fmt.Sprintf("lower(name) = lower($%d)", len(args)))
	}
	if term := q.Get("like"); term != "" {
		// Escape LIKE wildcards so user input matches literally.
		escaped := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(term)
		args = append(args, "%"+escaped+"%")
		where = append(where, fmt.Sprintf("name ILIKE $%d", len(args)))
		limit = " LIMIT 20"
	}

	query := `SELECT ` + productColumns + ` FROM products`
	if len(where) > 0 {
		query += " WHERE " + strings.Join(where, " AND ")
	}
	query += " ORDER BY id" + limit

	rows, err := db.Pool.Query(r.Context(), query, args...)
	if err != nil {
		internalError(w, r, "list products", err)
		return
	}
	defer rows.Close()

	products := make([]models.Product, 0) // [] instead of null in JSON
	for rows.Next() {
		var p models.Product
		if err := rows.Scan(&p.ID, &p.Code, &p.Name, &p.Price, &p.Stock); err != nil {
			internalError(w, r, "scan product", err)
			return
		}
		products = append(products, p)
	}
	if err := rows.Err(); err != nil {
		internalError(w, r, "iterate products", err)
		return
	}

	writeJSON(w, http.StatusOK, products)
}

// GetProduct returns one product by id.
func GetProduct(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "id must be a positive integer"})
		return
	}

	var p models.Product
	err = db.Pool.QueryRow(r.Context(),
		`SELECT `+productColumns+` FROM products WHERE id = $1`, id).
		Scan(&p.ID, &p.Code, &p.Name, &p.Price, &p.Stock)
	if errors.Is(err, pgx.ErrNoRows) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "product not found"})
		return
	}
	if err != nil {
		internalError(w, r, "get product", err)
		return
	}

	writeJSON(w, http.StatusOK, p)
}

// CreateProduct inserts a product and answers 201 with the persisted row
// (numeric rounding included) and a Location header.
func CreateProduct(w http.ResponseWriter, r *http.Request) {
	var p models.Product
	if err := readJSON(r, &p); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body: " + err.Error()})
		return
	}
	if msg := validateProduct(p); msg != "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": msg})
		return
	}
	if taken, err := nameTaken(r.Context(), p.Name, nil); err != nil {
		internalError(w, r, "check product name", err)
		return
	} else if taken {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "name already exists"})
		return
	}

	// code is optional: when empty let the sequence fallback generate it.
	explicitCode := p.Code != ""
	insert := `INSERT INTO products (name, price, stock) VALUES ($1, $2, $3)
		 RETURNING ` + productColumns
	args := []any{p.Name, p.Price, p.Stock}
	if explicitCode {
		insert = `INSERT INTO products (code, name, price, stock) VALUES ($1, $2, $3, $4)
		 RETURNING ` + productColumns
		args = []any{p.Code, p.Name, p.Price, p.Stock}
	}

	err := db.Pool.QueryRow(r.Context(), insert, args...).
		Scan(&p.ID, &p.Code, &p.Name, &p.Price, &p.Stock)
	if constraint, ok := isUniqueViolation(err); ok {
		writeJSON(w, http.StatusConflict, map[string]string{"error": conflictMessage(constraint)})
		return
	}
	if err != nil {
		internalError(w, r, "create product", err)
		return
	}
	if explicitCode {
		keepCodeSequenceAhead(r.Context(), p.Code)
	}

	// Audit trail: the row as persisted (numeric rounding included).
	logger.From(r.Context()).Info("product created",
		slog.Int("id", p.ID),
		slog.String("code", p.Code),
		slog.String("name", p.Name),
		slog.Float64("price", p.Price),
	)

	w.Header().Set("Location", "/api/products/"+strconv.Itoa(p.ID))
	writeJSON(w, http.StatusCreated, p)
}

// UpdateProduct patches only the fields present in the body (PATCH):
// it builds the SET clause dynamically with $1..$n placeholders.
func UpdateProduct(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "id must be a positive integer"})
		return
	}

	var patch models.ProductPatch
	if err := readJSON(r, &patch); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body: " + err.Error()})
		return
	}

	set := make([]string, 0, 3)
	args := make([]any, 0, 4)

	if v := patch.Name; v != nil {
		if strings.TrimSpace(*v) == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "name is required"})
			return
		}
		if taken, err := nameTaken(r.Context(), *v, &id); err != nil {
			internalError(w, r, "check product name", err)
			return
		} else if taken {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "name already exists"})
			return
		}
		args = append(args, *v)
		set = append(set, fmt.Sprintf("name = $%d", len(args)))
	}
	if v := patch.Price; v != nil {
		if *v < 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "price must be >= 0"})
			return
		}
		args = append(args, *v)
		set = append(set, fmt.Sprintf("price = $%d", len(args)))
	}
	if v := patch.Code; v != nil {
		if !digitsOnly.MatchString(*v) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "code must contain only digits"})
			return
		}
		args = append(args, *v)
		set = append(set, fmt.Sprintf("code = $%d", len(args)))
	}
	if v := patch.Stock; v != nil {
		if *v < 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "stock must be >= 0"})
			return
		}
		args = append(args, *v)
		set = append(set, fmt.Sprintf("stock = $%d", len(args)))
	}
	if len(set) == 0 {
		writeJSON(w, http.StatusBadRequest,
			map[string]string{"error": "no fields to update (send code, name, price and/or stock)"})
		return
	}

	args = append(args, id)
	query := fmt.Sprintf(`UPDATE products SET %s WHERE id = $%d RETURNING %s`,
		strings.Join(set, ", "), len(args), productColumns)

	var p models.Product
	err = db.Pool.QueryRow(r.Context(), query, args...).
		Scan(&p.ID, &p.Code, &p.Name, &p.Price, &p.Stock)
	if constraint, ok := isUniqueViolation(err); ok {
		writeJSON(w, http.StatusConflict, map[string]string{"error": conflictMessage(constraint)})
		return
	}
	if errors.Is(err, pgx.ErrNoRows) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "product not found"})
		return
	}
	if err != nil {
		internalError(w, r, "update product", err)
		return
	}
	if patch.Code != nil {
		keepCodeSequenceAhead(r.Context(), *patch.Code)
	}

	// Audit trail: the final state of the row after the patch.
	logger.From(r.Context()).Info("product updated",
		slog.Int("id", p.ID),
		slog.String("code", p.Code),
		slog.String("name", p.Name),
		slog.Float64("price", p.Price),
	)

	writeJSON(w, http.StatusOK, p)
}

// DeleteProduct removes a product and answers 204 on success.
func DeleteProduct(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "id must be a positive integer"})
		return
	}

	tag, err := db.Pool.Exec(r.Context(), `DELETE FROM products WHERE id = $1`, id)
	if isForeignKeyViolation(err) {
		writeJSON(w, http.StatusConflict,
			map[string]string{"error": "product has sales and cannot be deleted"})
		return
	}
	if err != nil {
		internalError(w, r, "delete product", err)
		return
	}
	if tag.RowsAffected() == 0 {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "product not found"})
		return
	}

	// Audit trail: the row is gone, only the id is left to log.
	logger.From(r.Context()).Info("product deleted", slog.Int("id", id))

	w.WriteHeader(http.StatusNoContent)
}
