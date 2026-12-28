package admin

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"unicode/utf8"

	"offline-first/internal/platform/apperr"
	"offline-first/internal/platform/cache"
	"offline-first/internal/platform/logger"
)

// Service owns the admin rules: the sale report review workflow, supplier
// validation and the audit log. It knows neither net/http (it takes a
// context and plain values) nor pgx (it only talks to the repository),
// and every failure is an *apperr.Error.
type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

// ListSuppliers returns every supplier.
func (s *Service) ListSuppliers(ctx context.Context) ([]Supplier, error) {
	return s.repo.ListSuppliers(ctx)
}

// GetSupplier returns one supplier with the count of packages it sells.
func (s *Service) GetSupplier(ctx context.Context, id int) (SupplierDetail, error) {
	return s.repo.GetSupplier(ctx, id)
}

// CreateSupplier validates the payload and inserts a new supplier.
func (s *Service) CreateSupplier(ctx context.Context, in SupplierInput) (Supplier, error) {
	if msg := validateSupplier(in); msg != "" {
		return Supplier{}, apperr.Invalid(msg)
	}
	supplier, err := s.repo.CreateSupplier(ctx, normalizeSupplier(in))
	if err != nil {
		return Supplier{}, err
	}
	logger.From(ctx).Info("supplier created",
		slog.Int64("id", supplier.ID),
		slog.String("name", supplier.Name),
	)
	return supplier, nil
}

// UpdateSupplier validates the payload and applies a full edit.
func (s *Service) UpdateSupplier(ctx context.Context, id int, in SupplierInput) (Supplier, error) {
	if msg := validateSupplier(in); msg != "" {
		return Supplier{}, apperr.Invalid(msg)
	}
	supplier, err := s.repo.UpdateSupplier(ctx, id, normalizeSupplier(in))
	if err != nil {
		return Supplier{}, err
	}
	// Inventory responses embed the supplier name (cache-aside in the
	// inventory slice), so the edit has to drop that catalog too.
	cache.Invalidate("inventory")
	logger.From(ctx).Info("supplier updated",
		slog.Int64("id", supplier.ID),
		slog.String("name", supplier.Name),
	)
	return supplier, nil
}

// DeleteSupplier removes a supplier (its inventory packages go with it, and
// the recipes and products that depended on them are recalculated in the
// same transaction).
func (s *Service) DeleteSupplier(ctx context.Context, id int) error {
	if err := s.repo.DeleteSupplier(ctx, id); err != nil {
		return err
	}
	// The cascaded delete removed the offers and the repository
	// recalculated the affected recipes and products: every catalog that
	// read them is stale now.
	cache.Invalidate("inventory", "recipe", "product")
	logger.From(ctx).Info("supplier deleted", slog.Int("id", id))
	return nil
}

const maxImportRows = 1000

// ImportSuppliers validates and writes a batch of suppliers with their nested
// offers in a single transaction (all-or-nothing). A row with ID set targets
// an existing supplier and only adds its offers.
func (s *Service) ImportSuppliers(ctx context.Context, items []SupplierImportItem) (SupplierImportResult, error) {
	if len(items) == 0 {
		return SupplierImportResult{}, apperr.Invalid("suppliers must contain at least one row")
	}
	if len(items) > maxImportRows {
		return SupplierImportResult{}, apperr.Invalid(fmt.Sprintf("too many rows: %d (max %d)", len(items), maxImportRows))
	}

	var problems []string
	var existingIDs []int64
	var ingredientIDs, unitIDs []int
	seenNames := make(map[string]int, len(items))

	// Phase 1: syntax and duplicates inside the file, no database yet.
	for i := range items {
		row := i + 1
		it := &items[i]
		if it.ID > 0 {
			existingIDs = appendUniqueInt64(existingIDs, it.ID)
		} else {
			in := normalizeSupplier(SupplierInput{
				Name:         it.Name,
				ContactEmail: it.ContactEmail,
				Phone:        it.Phone,
			})
			it.Name, it.ContactEmail, it.Phone = in.Name, in.ContactEmail, in.Phone
			if msg := validateSupplier(in); msg != "" {
				problems = append(problems, fmt.Sprintf("row %d: %s", row, msg))
			}
			if it.Name != "" {
				key := strings.ToLower(it.Name)
				if prev, dup := seenNames[key]; dup {
					problems = append(problems, fmt.Sprintf("row %d: name %q already used by row %d", row, it.Name, prev))
				} else {
					seenNames[key] = row
				}
			}
		}
		for j, offer := range it.Offers {
			prow := fmt.Sprintf("row %d", row)
			if len(it.Offers) > 1 {
				prow = fmt.Sprintf("row %d offer %d", row, j+1)
			}
			if offer.IngredientID <= 0 {
				problems = append(problems, prow+": ingredientId must be a positive integer")
			} else {
				ingredientIDs = appendUnique(ingredientIDs, offer.IngredientID)
			}
			if offer.PackageQuantity <= 0 {
				problems = append(problems, prow+": packageQuantity must be > 0")
			}
			if offer.Price < 0 {
				problems = append(problems, prow+": price must be >= 0")
			}
			if offer.UnitID < 0 {
				problems = append(problems, prow+": unitId must be a positive integer")
			} else if offer.UnitID > 0 {
				unitIDs = appendUnique(unitIDs, offer.UnitID)
			}
		}
	}
	if len(problems) > 0 {
		return SupplierImportResult{}, apperr.Invalid(strings.Join(problems, "; "))
	}

	// Phase 2: references and conflicts against the stored data.
	existingSuppliers, err := s.repo.SupplierIDs(ctx, existingIDs)
	if err != nil {
		return SupplierImportResult{}, err
	}
	existingNames, err := s.repo.SupplierNames(ctx)
	if err != nil {
		return SupplierImportResult{}, err
	}
	ingredients, err := s.repo.IngredientUnits(ctx, ingredientIDs)
	if err != nil {
		return SupplierImportResult{}, err
	}
	unitTypes, err := s.repo.UnitTypes(ctx, unitIDs)
	if err != nil {
		return SupplierImportResult{}, err
	}

	var conflicts []string
	creates := make([]supplierCreate, 0, len(items))
	existing := make([]supplierExisting, 0, len(items))
	offersCount := 0

	for i, it := range items {
		row := i + 1
		if it.ID > 0 && !existingSuppliers[it.ID] {
			problems = append(problems, fmt.Sprintf("row %d: supplier not found", row))
			continue
		}

		resolved, bad := resolveOffers(row, it.Offers, ingredients, unitTypes)
		problems = append(problems, bad...)
		if len(bad) > 0 {
			continue
		}
		offersCount += len(resolved)

		if it.ID > 0 {
			if len(resolved) > 0 {
				existing = append(existing, supplierExisting{ID: it.ID, Offers: resolved})
			}
			continue
		}

		conflict := false
		for n := range existingNames {
			if strings.EqualFold(n, it.Name) {
				conflicts = append(conflicts, fmt.Sprintf("row %d: name already exists", row))
				conflict = true
				break
			}
		}
		if conflict {
			continue
		}
		creates = append(creates, supplierCreate{
			Input:  SupplierInput{Name: it.Name, ContactEmail: it.ContactEmail, Phone: it.Phone},
			Offers: resolved,
		})
	}
	if len(problems) > 0 {
		return SupplierImportResult{}, apperr.Invalid(strings.Join(problems, "; "))
	}
	if len(conflicts) > 0 {
		return SupplierImportResult{}, apperr.Conflict(strings.Join(conflicts, "; "))
	}

	if len(creates) > 0 || len(existing) > 0 {
		if err := s.repo.BulkImportSuppliers(ctx, creates, existing); err != nil {
			return SupplierImportResult{}, err
		}
		// The import creates offers, so inventory and the prices built
		// from the ingredient_unit_prices view are stale now.
		cache.Invalidate("inventory", "recipe", "product")
	}

	result := SupplierImportResult{Imported: len(creates) + offersCount}
	logger.From(ctx).Info("suppliers imported",
		slog.Int("imported", result.Imported),
		slog.Int("suppliers", len(creates)),
		slog.Int("offers", offersCount),
	)
	return result, nil
}

// resolveOffers validates the ingredient and unit references of the offers
// of one row and fills each missing unitId with the ingredient's own unit.
func resolveOffers(row int, offers []SupplierOfferInput, ingredients map[int]ingredientUnit, unitTypes map[int]string) ([]SupplierOfferInput, []string) {
	resolved := make([]SupplierOfferInput, 0, len(offers))
	var problems []string
	for j, offer := range offers {
		prow := fmt.Sprintf("row %d", row)
		if len(offers) > 1 {
			prow = fmt.Sprintf("row %d offer %d", row, j+1)
		}
		ing, ok := ingredients[offer.IngredientID]
		if !ok {
			problems = append(problems, prow+": ingredient not found")
			continue
		}
		if offer.UnitID == 0 {
			offer.UnitID = ing.UnitID
		} else {
			unitType, ok := unitTypes[offer.UnitID]
			if !ok {
				problems = append(problems, prow+": unit not found")
				continue
			}
			if unitType != ing.UnitType {
				problems = append(problems, prow+": unit type is not compatible with the ingredient unit")
				continue
			}
		}
		resolved = append(resolved, offer)
	}
	return resolved, problems
}

func appendUniqueInt64(ids []int64, id int64) []int64 {
	for _, existing := range ids {
		if existing == id {
			return ids
		}
	}
	return append(ids, id)
}

func appendUnique(ids []int, id int) []int {
	for _, existing := range ids {
		if existing == id {
			return ids
		}
	}
	return append(ids, id)
}

// ListReportedSales returns the admin review queue: every reported sale
// with its reason and status, newest report first.
func (s *Service) ListReportedSales(ctx context.Context) ([]SaleReportItem, error) {
	return s.repo.ListReportedSales(ctx)
}

// ApproveReport marks a pending report as approved. Approving twice is a
// Conflict; a sale nobody reported is a NotFound.
func (s *Service) ApproveReport(ctx context.Context, saleID int) error {
	status, err := s.repo.GetReportStatus(ctx, saleID)
	if err != nil {
		return err
	}
	if status == ReportStatusApproved {
		return apperr.Conflict("report already approved")
	}
	if err := s.repo.ApproveReport(ctx, saleID); err != nil {
		return err
	}
	logger.From(ctx).Info("sale report approved", slog.Int("sale_id", saleID))
	return nil
}

// CancelReport un-reports a sale (putting it back into the sales total).
func (s *Service) CancelReport(ctx context.Context, saleID int) error {
	if err := s.repo.CancelReport(ctx, saleID); err != nil {
		return err
	}
	logger.From(ctx).Info("sale report cancelled", slog.Int("sale_id", saleID))
	return nil
}

// validateSupplier normalizes the payload and returns a client-safe
// message when it is invalid.
func validateSupplier(in SupplierInput) string {
	name := strings.TrimSpace(in.Name)
	email := strings.ToLower(strings.TrimSpace(in.ContactEmail))
	phone := strings.TrimSpace(in.Phone)

	switch {
	case name == "":
		return "name is required"
	case utf8.RuneCountInString(name) > 120:
		return "name must be at most 120 characters"
	case email == "":
		return "contact_email is required"
	case utf8.RuneCountInString(email) > 254:
		return "contact_email must be at most 254 characters"
	case utf8.RuneCountInString(phone) > 40:
		return "phone must be at most 40 characters"
	}
	return ""
}

// normalizeSupplier trims and lowercases the fields once validated, so
// the repository binds clean values.
func normalizeSupplier(in SupplierInput) SupplierInput {
	in.Name = strings.TrimSpace(in.Name)
	in.ContactEmail = strings.ToLower(strings.TrimSpace(in.ContactEmail))
	in.Phone = strings.TrimSpace(in.Phone)
	return in
}
