package product

import (
	"context"
	"fmt"
	"log/slog"
	"regexp"
	"strings"

	"auth/internal/platform/apperr"
	"auth/internal/platform/logger"
	"auth/internal/platform/metrics"
)

// digitsOnly matches a barcode value (numeric content, leading zeros allowed).
var digitsOnly = regexp.MustCompile(`^[0-9]+$`)

// maxImportRows caps one import to POST /api/products: the whole batch
// runs in a single transaction, so the file must stay bounded.
const maxImportRows = 1000

// Service holds the product business rules. It knows validation, the
// request-scoped logger and the business metrics, but neither net/http
// (it receives a context, not a request) nor pgx (it only talks to the
// repository). Every failure it reports is an *apperr.Error.
type Service struct {
	repo *Repository
}

// NewService wires the service to its repository.
func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

// List returns the products matching f. code is validated here (not in the
// repository) because "barcodes are digits only" is a domain rule, not a SQL
// concern.
func (s *Service) List(ctx context.Context, f ListFilter) ([]Product, error) {
	if f.Code != "" && !digitsOnly.MatchString(f.Code) {
		return nil, apperr.Invalid("code must contain only digits")
	}
	return s.repo.List(ctx, f)
}

// Get returns one product by id.
func (s *Service) Get(ctx context.Context, id int) (Product, error) {
	return s.repo.Get(ctx, id)
}

// Create validates the payload, refuses a name another product already
// uses and persists the row. The success side effects (audit line and
// business metric) happen only after the row is really committed.
func (s *Service) Create(ctx context.Context, in Product) (Product, error) {
	if msg := validate(in); msg != "" {
		return Product{}, apperr.Invalid(msg)
	}

	taken, err := s.repo.NameTaken(ctx, in.Name, nil)
	if err != nil {
		return Product{}, err
	}
	if taken {
		return Product{}, apperr.Conflict("name already exists")
	}

	p, err := s.repo.Create(ctx, in)
	if err != nil {
		return Product{}, err
	}

	// Audit trail: the row as persisted (numeric rounding included).
	logger.From(ctx).Info("product created",
		slog.Int("id", p.ID),
		slog.String("code", p.Code),
		slog.String("name", p.Name),
		slog.Float64("price", p.Price),
	)

	// Business metric: products_created_total.
	metrics.ProductsCreated.Inc()

	return p, nil
}

// Import validates every row of the file, decides per row whether it
// creates a product, updates one or changes nothing, and writes the whole
// batch as a single repository transaction. Nothing is written when any
// row is invalid or conflicts: the import is all or nothing.
func (s *Service) Import(ctx context.Context, items []ImportItem) (ImportResult, error) {
	if len(items) == 0 {
		return ImportResult{}, apperr.Invalid("items must contain at least one row")
	}
	if len(items) > maxImportRows {
		return ImportResult{}, apperr.Invalid(
			fmt.Sprintf("too many rows: %d (max %d)", len(items), maxImportRows))
	}

	// 1) Every row must be well formed before anything else is checked:
	// one bad row fails the import, so all the problems are reported at
	// once with their row number (1-based, the file header not counted).
	var problems []string
	codes := make([]string, 0, len(items)) // unique, in row order
	names := make([]string, 0, len(items)) // unique, in row order
	seenCodes := make(map[string]int, len(items))
	seenNames := make(map[string]bool, len(items))
	for i, it := range items {
		row := i + 1
		stock := 0
		if it.Stock != nil {
			stock = *it.Stock
		}
		if msg := validate(Product{Code: it.Code, Name: it.Name, Price: it.Price, Stock: stock}); msg != "" {
			problems = append(problems, fmt.Sprintf("row %d: %s", row, msg))
			continue
		}
		if it.Code != "" {
			if prev, dup := seenCodes[it.Code]; dup {
				problems = append(problems,
					fmt.Sprintf("row %d: code %s already used by row %d", row, it.Code, prev))
				continue
			}
			seenCodes[it.Code] = row
			codes = append(codes, it.Code)
		}
		if !seenNames[it.Name] {
			seenNames[it.Name] = true
			names = append(names, it.Name)
		}
	}
	if len(problems) > 0 {
		return ImportResult{}, apperr.Invalid(strings.Join(problems, "; "))
	}

	// 2) One query for the codes of the file and one for its names: the
	// rest of the import is decided in memory.
	existing, err := s.repo.GetByCodes(ctx, codes)
	if err != nil {
		return ImportResult{}, err
	}
	taken, err := s.repo.NamesTaken(ctx, names)
	if err != nil {
		return ImportResult{}, err
	}

	// Products matched by code belong to the batch: their current names
	// are free to move, so they never block another row of the file.
	batchIDs := make(map[int]bool, len(existing))
	for _, p := range existing {
		batchIDs[p.ID] = true
	}

	// 3) Diff every row against the stored product. A name conflict is
	// either a name another product (outside the batch) already owns or
	// the same name twice inside the file; both fail the whole import.
	var conflicts []string
	creates := make([]Product, 0, len(items))
	updates := make([]importUpdate, 0, len(items))
	seenRowNames := make(map[string]int, len(items))
	skipped := 0
	for i, it := range items {
		row := i + 1
		if prev, dup := seenRowNames[strings.ToLower(it.Name)]; dup {
			conflicts = append(conflicts,
				fmt.Sprintf("row %d: name %q already used by row %d", row, it.Name, prev))
			continue
		}
		seenRowNames[strings.ToLower(it.Name)] = row
		if id, ok := taken[it.Name]; ok && !batchIDs[id] {
			conflicts = append(conflicts, fmt.Sprintf("row %d: name already exists", row))
			continue
		}

		ex, exists := existing[it.Code] // "" never matches: lookups are by code value
		if !exists {
			stock := 0
			if it.Stock != nil {
				stock = *it.Stock
			}
			creates = append(creates,
				Product{Code: it.Code, Name: it.Name, Price: it.Price, Stock: stock})
			continue
		}
		sameName := ex.Name == it.Name
		samePrice := ex.Price == it.Price
		sameStock := it.Stock == nil || ex.Stock == *it.Stock
		if sameName && samePrice && sameStock {
			skipped++
			continue
		}
		updates = append(updates,
			importUpdate{ID: ex.ID, Name: it.Name, Price: it.Price, Stock: it.Stock})
	}
	if len(conflicts) > 0 {
		return ImportResult{}, apperr.Conflict(strings.Join(conflicts, "; "))
	}

	// 4) Write everything in one transaction (no-op when the file only
	// repeats what the database already stores).
	if len(creates) > 0 || len(updates) > 0 {
		if err := s.repo.BulkImport(ctx, creates, updates); err != nil {
			return ImportResult{}, err
		}
	}

	result := ImportResult{Imported: len(creates), Updated: len(updates), Skipped: skipped}

	// Audit trail: one line per file instead of one per row.
	logger.From(ctx).Info("products imported",
		slog.Int("imported", result.Imported),
		slog.Int("updated", result.Updated),
		slog.Int("skipped", result.Skipped),
	)

	// Business metric: products_created_total counts imported rows too.
	if result.Imported > 0 {
		metrics.ProductsCreated.Add(float64(result.Imported))
	}

	return result, nil
}

// Update validates the patch (each field present is checked on its own,
// and at least one field must be sent) and applies it.
func (s *Service) Update(ctx context.Context, id int, patch ProductPatch) (Product, error) {
	// The checks run in the order the API documents them: a missing name
	// is reported before the uniqueness check, which is reported before
	// price, code and stock.
	if v := patch.Name; v != nil {
		if strings.TrimSpace(*v) == "" {
			return Product{}, apperr.Invalid("name is required")
		}
		taken, err := s.repo.NameTaken(ctx, *v, &id)
		if err != nil {
			return Product{}, err
		}
		if taken {
			return Product{}, apperr.Conflict("name already exists")
		}
	}
	if v := patch.Price; v != nil && *v < 0 {
		return Product{}, apperr.Invalid("price must be >= 0")
	}
	if v := patch.Code; v != nil && !digitsOnly.MatchString(*v) {
		return Product{}, apperr.Invalid("code must contain only digits")
	}
	if v := patch.Stock; v != nil && *v < 0 {
		return Product{}, apperr.Invalid("stock must be >= 0")
	}
	if patch.Name == nil && patch.Price == nil && patch.Code == nil && patch.Stock == nil {
		return Product{}, apperr.Invalid("no fields to update (send code, name, price and/or stock)")
	}

	p, err := s.repo.Update(ctx, id, patch)
	if err != nil {
		return Product{}, err
	}

	// Audit trail: the final state of the row after the patch.
	logger.From(ctx).Info("product updated",
		slog.Int("id", p.ID),
		slog.String("code", p.Code),
		slog.String("name", p.Name),
		slog.Float64("price", p.Price),
	)

	return p, nil
}

// Delete removes a product, refusing the ones a sale still points at.
func (s *Service) Delete(ctx context.Context, id int) error {
	if err := s.repo.Delete(ctx, id); err != nil {
		return err
	}

	// Audit trail: the row is gone, only the id is left to log.
	logger.From(ctx).Info("product deleted", slog.Int("id", id))
	return nil
}

// validate returns an error message when the payload is not valid.
// code is optional: when empty the database generates it (sequence fallback).
func validate(p Product) string {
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
