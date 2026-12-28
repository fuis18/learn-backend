package sales

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"offline-first/internal/platform/apperr"
	"offline-first/internal/platform/cache"
	"offline-first/internal/platform/logger"
	"offline-first/internal/platform/metrics"
)

var (
	// dateRe matches "YYYY-MM-DD" (a calendar date, as sent by the UI).
	dateRe = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	// timeRe matches "HH:MM" in 24h format (as sent by <input type="time">).
	timeRe = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)
)

// Service holds the sales business rules: query validation, sale
// validation, the recomputed total and the audit/metric side effects. It
// knows neither net/http (it takes a context and plain values) nor pgx (it
// only talks to the repository), and every failure is an *apperr.Error.
type Service struct {
	repo *Repository
}

// NewService wires the service to its repository.
func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

// List answers the sales table: the validated filter selects the page and
// the aggregates the repository computes for the whole filtered set.
func (s *Service) List(ctx context.Context, p ListParams) (SalesListResponse, error) {
	f, err := validateFilter(p)
	if err != nil {
		return SalesListResponse{}, err
	}
	if err := validatePage(p, &f); err != nil {
		return SalesListResponse{}, err
	}
	return s.repo.List(ctx, f)
}

// Export answers the CSV/Excel download: same filter, no pagination.
func (s *Service) Export(ctx context.Context, p ListParams) (SalesExport, error) {
	f, err := validateFilter(p)
	if err != nil {
		return SalesExport{}, err
	}
	return s.repo.Export(ctx, f)
}

// Items returns the lines of a sale that exists.
func (s *Service) Items(ctx context.Context, id int) ([]SaleItem, error) {
	exists, err := s.repo.SaleExists(ctx, id)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, apperr.NotFound("sale not found")
	}
	return s.repo.Items(ctx, id)
}

// Create validates the lines, recomputes the total from them (the client
// total is advisory only), checks every referenced product exists and writes
// sale + items + the ingredient stock movement in one transaction.
func (s *Service) Create(ctx context.Context, in CreateSale) (Sale, error) {
	if len(in.Items) == 0 {
		return Sale{}, apperr.Invalid("items must not be empty")
	}

	var (
		total   float64
		seen    = make(map[int]bool, len(in.Items))
		prodIDs = make([]int32, 0, len(in.Items))
	)
	for i, it := range in.Items {
		switch {
		case it.ProductID <= 0:
			return Sale{}, apperr.Invalid(
				fmt.Sprintf("items[%d].product_id must be a positive integer", i))
		case it.Quantity < 0:
			return Sale{}, apperr.Invalid(
				fmt.Sprintf("items[%d].quantity must be >= 0", i))
		case it.Price < 0:
			return Sale{}, apperr.Invalid(
				fmt.Sprintf("items[%d].price must be >= 0", i))
		case seen[it.ProductID]:
			return Sale{}, apperr.Invalid("items must not repeat the same product")
		}
		seen[it.ProductID] = true
		prodIDs = append(prodIDs, int32(it.ProductID))
		total += float64(it.Quantity) * it.Price
	}
	total = math.Round(total*100) / 100 // NUMERIC(12, 2) precision

	// Every referenced product must exist before inserting anything.
	found, err := s.repo.ExistingProductIDs(ctx, prodIDs)
	if err != nil {
		return Sale{}, err
	}
	for _, pid := range prodIDs {
		if !found[int(pid)] {
			return Sale{}, apperr.Invalid(
				"product " + strconv.Itoa(int(pid)) + " does not exist")
		}
	}

	sale, err := s.repo.Create(ctx, total, in.Items)
	if err != nil {
		return Sale{}, err
	}

	// Audit trail: the sale as committed (server-computed total).
	logger.From(ctx).Info("sale created",
		slog.Int("id", sale.ID),
		slog.Int("items", len(in.Items)),
		slog.Float64("total", sale.Total),
	)

	// Business metrics: sales_created_total and the sale amount histogram.
	metrics.SalesCreated.Inc()
	metrics.SaleTotals.Observe(sale.Total)

	// The sale spent ingredient stock inside the transaction: every cached
	// ingredient row and list now carries a different number, and the
	// derived products.stock moved with it.
	cache.Invalidate("ingredient", "product")

	return sale, nil
}

// CreateReport flags a sale as reported: the reason is mandatory and a sale
// can only be reported once.
func (s *Service) CreateReport(ctx context.Context, id int, reason string) (SaleReport, error) {
	if strings.TrimSpace(reason) == "" {
		return SaleReport{}, apperr.Invalid("reason is required")
	}

	exists, err := s.repo.SaleExists(ctx, id)
	if err != nil {
		return SaleReport{}, err
	}
	if !exists {
		return SaleReport{}, apperr.NotFound("sale not found")
	}

	report, err := s.repo.CreateReport(ctx, id, strings.TrimSpace(reason))
	if err != nil {
		return SaleReport{}, err
	}

	// Audit trail: reporting a sale is the action worth leaving a trace of.
	logger.From(ctx).Info("sale reported",
		slog.Int("sale_id", report.SaleID),
		slog.String("reason", report.Reason),
	)
	return report, nil
}

// GetReport returns the stored report of a sale. A sale without a report is
// a KindNotFound ("report not found"), the normal answer to "is this sale
// reported?" — not a server failure.
func (s *Service) GetReport(ctx context.Context, id int) (SaleReport, error) {
	return s.repo.GetReport(ctx, id)
}

// DeleteReport cancels the user's own report before an admin reviews it.
// Cancelling twice (or never reporting at all) is a KindNotFound.
func (s *Service) DeleteReport(ctx context.Context, id int) error {
	if err := s.repo.DeleteReport(ctx, id); err != nil {
		return err
	}
	logger.From(ctx).Info("sale report cancelled", slog.Int("sale_id", id))
	return nil
}

// Delete removes a sale with its items and report.
func (s *Service) Delete(ctx context.Context, id int) error {
	if err := s.repo.Delete(ctx, id); err != nil {
		return err
	}
	// Deleting gives the stock back, so the cached ingredient rows and
	// lists are stale the same way Create made them stale — and so is the
	// products.stock the sale had moved.
	cache.Invalidate("ingredient", "product")
	// Audit trail: the row is gone, only the id is left to log.
	logger.From(ctx).Info("sale deleted", slog.Int("sale_id", id))
	return nil
}

// validateFilter checks the date/time bounds and returns the filter to hand
// to the repository. A non-nil error is a client mistake (HTTP 400).
func validateFilter(p ListParams) (ListFilter, error) {
	var f ListFilter

	if (p.From == "") != (p.To == "") {
		return f, apperr.Invalid("from and to must be sent together")
	}
	if p.From != "" {
		if msg := parseDateParam("from", p.From); msg != "" {
			return f, apperr.Invalid(msg)
		}
		if msg := parseDateParam("to", p.To); msg != "" {
			return f, apperr.Invalid(msg)
		}
		if p.From > p.To {
			return f, apperr.Invalid("from must not be after to")
		}
		f.From, f.To = p.From, p.To
	}

	if (p.TimeFrom == "") != (p.TimeTo == "") {
		return f, apperr.Invalid("timeFrom and timeTo must be sent together")
	}
	if p.TimeFrom != "" {
		if msg := parseTimeParam("timeFrom", p.TimeFrom); msg != "" {
			return f, apperr.Invalid(msg)
		}
		if msg := parseTimeParam("timeTo", p.TimeTo); msg != "" {
			return f, apperr.Invalid(msg)
		}
		if p.TimeFrom > p.TimeTo {
			return f, apperr.Invalid("timeFrom must not be after timeTo")
		}
		f.TimeFrom, f.TimeTo = p.TimeFrom, p.TimeTo
	}
	return f, nil
}

// validatePage reads ?limit= and ?offset= with bounds: limit 1..100
// (default 10), offset >= 0 (default 0).
func validatePage(p ListParams, f *ListFilter) error {
	limit, offset := 10, 0

	if v := p.Limit; v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 100 {
			return apperr.Invalid("limit must be an integer between 1 and 100")
		}
		limit = n
	}
	if v := p.Offset; v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			return apperr.Invalid("offset must be a non-negative integer")
		}
		offset = n
	}

	f.Limit, f.Offset = limit, offset
	return nil
}

// parseDateParam validates a YYYY-MM-DD query value. It returns the value
// unchanged (so it can be bound as a $n::date) and a message for a 400.
func parseDateParam(name, value string) string {
	if !dateRe.MatchString(value) {
		return name + " must be a date in YYYY-MM-DD format"
	}
	if _, err := time.Parse("2006-01-02", value); err != nil {
		return name + " must be a valid calendar date"
	}
	return ""
}

// parseTimeParam validates an HH:MM query value (24h).
func parseTimeParam(name, value string) string {
	if !timeRe.MatchString(value) {
		return name + " must be a time in HH:MM format"
	}
	return ""
}
