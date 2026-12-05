package admin

import (
        "context"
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

// GetSupplier returns one supplier with its presentation count.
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
        // Presentation responses embed the supplier name (cache-aside in
        // the presentation slice), so the edit has to drop that catalog
        // too.
        cache.Invalidate("presentation")
        logger.From(ctx).Info("supplier updated",
                slog.Int64("id", supplier.ID),
                slog.String("name", supplier.Name),
        )
        return supplier, nil
}

// DeleteSupplier removes a supplier (its presentations go with it, and the
// recipes that costed their ingredients through them are recalculated in the
// same transaction).
func (s *Service) DeleteSupplier(ctx context.Context, id int) error {
        if err := s.repo.DeleteSupplier(ctx, id); err != nil {
                return err
        }
        // The cascaded delete removed presentations and the repository
        // recalculated the affected recipes: every catalog that read them is
        // stale now.
        cache.Invalidate("presentation", "recipe", "product")
        logger.From(ctx).Info("supplier deleted", slog.Int("id", id))
        return nil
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
