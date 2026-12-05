// Package metrics exposes the application to Prometheus.
//
// It has four parts:
//
//   - Handler: the http.Handler served at GET /metrics. It answers every
//     metric registered on the default registry in the Prometheus exposition
//     format: ours, plus the standard Go runtime (go_*) and process
//     (process_*) collectors that the client library registers for free.
//   - Instrument: an HTTP middleware with the RED metrics (rate, errors,
//     duration) of every route, so dashboards can show traffic and latency
//     without touching a single controller.
//   - Business metrics: counters/histograms that services increment when
//     something worth watching happens (a product or a sale is created).
//   - Cache and database metrics: cache hits/misses, recorded by the cache
//     package itself, and SQL counts/durations fed by the pgx tracer
//     through db.SetQueryObserver (wired in init, because db cannot import
//     this package: metrics already imports db for the pool collector).
//
// All metrics are registered on the default registry with promauto, so any
// import of this package is enough to make them appear on /metrics.
package metrics

import (
        "net/http"
        "strconv"
        "time"

        "github.com/prometheus/client_golang/prometheus"
        "github.com/prometheus/client_golang/prometheus/promauto"
        "github.com/prometheus/client_golang/prometheus/promhttp"

        "offline-first/internal/platform/db"
)

// Handler serves all registered metrics (text and OpenMetrics formats are
// negotiated with the scraper). main mounts it at GET /metrics.
func Handler() http.Handler {
        return promhttp.Handler()
}

// ---- HTTP metrics (RED: rate, errors, duration) ----

var (
        // requestsTotal counts every request by method, matched route and
        // final status. rate() over it in PromQL gives requests per second,
        // and the status label feeds error-ratio queries (5xx / total).
        requestsTotal = promauto.NewCounterVec(prometheus.CounterOpts{
                Name: "http_requests_total",
                Help: "Total HTTP requests processed, by method, matched route and status code.",
        }, []string{"method", "route", "status"})

        // requestDuration observes the whole handler time in seconds.
        // histogram_quantile() over its *_bucket series yields p50/p95/p99.
        requestDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
                Name:    "http_request_duration_seconds",
                Help:    "HTTP request latency in seconds, by method and matched route.",
                Buckets: []float64{.005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5, 10},
        }, []string{"method", "route"})

        // requestsInFlight counts the requests being served right now:
        // a number that keeps climbing is the classic saturation signal.
        requestsInFlight = promauto.NewGauge(prometheus.GaugeOpts{
                Name: "http_requests_in_flight",
                Help: "Number of HTTP requests currently being served.",
        })
)

type statusRecorder struct {
        http.ResponseWriter
        status      int
        wroteHeader bool
}

func (r *statusRecorder) WriteHeader(code int) {
        if r.wroteHeader {
                return
        }
        r.status = code
        r.wroteHeader = true
        r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Write(b []byte) (int, error) {
        if !r.wroteHeader {
                r.WriteHeader(http.StatusOK)
        }
        return r.ResponseWriter.Write(b)
}

// Instrument wraps the router with the RED metrics. It must sit OUTSIDE
// middleware.Recover: a handler panic is turned into a 500 by Recover while
// unwinding, and the deferred observations below then run with the final
// status already recorded (a 500, not the initial 200).
//
// The route label is r.Pattern, which the stdlib ServeMux fills with the
// pattern that matched ("GET /api/products/{id}"). Using the pattern instead
// of the raw path keeps the label cardinality bounded: every product id
// shares one series instead of creating a new one per request. Requests that
// match no route (404/405) fall back to "unmatched".
func Instrument(next http.Handler) http.Handler {
        return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
                if r.URL.Path == "/metrics" {
                        next.ServeHTTP(w, r)
                        return
                }

                requestsInFlight.Inc()
                rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
                start := time.Now()

                defer func() {
                        route := r.Pattern
                        if route == "" {
                                route = "unmatched"
                        }
                        elapsed := time.Since(start).Seconds()
                        requestsTotal.WithLabelValues(r.Method, route, strconv.Itoa(rec.status)).Inc()
                        requestDuration.WithLabelValues(r.Method, route).Observe(elapsed)
                        requestsInFlight.Dec()
                }()

                next.ServeHTTP(rec, r)
        })
}

// ---- Business metrics ----

var (
        // ProductsCreated counts products successfully created
        // (POST /api/products -> 201). Incremented by the product service.
        ProductsCreated = promauto.NewCounter(prometheus.CounterOpts{
                Name: "products_created_total",
                Help: "Total products created.",
        })

        // SalesCreated counts sales committed (POST /api/sales -> 201).
        // Incremented by the sales service after the transaction commits.
        SalesCreated = promauto.NewCounter(prometheus.CounterOpts{
                Name: "sales_created_total",
                Help: "Total sales created.",
        })

        // SaleTotals observes the server-computed amount of each committed
        // sale, so a dashboard can show both how many sales and how big
        // they are (average, percentiles) without touching the database.
        SaleTotals = promauto.NewHistogram(prometheus.HistogramOpts{
                Name:    "sale_total_amount",
                Help:    "Server-computed total of each created sale.",
                Buckets: []float64{1, 5, 10, 25, 50, 100, 250, 500, 1000},
        })

        // AuthRegistrations counts accounts successfully created.
        AuthRegistrations = promauto.NewCounter(prometheus.CounterOpts{
                Name: "auth_registrations_total",
                Help: "Total user registrations completed.",
        })

        // AuthLogins counts successful logins (a new session was created).
        AuthLogins = promauto.NewCounter(prometheus.CounterOpts{
                Name: "auth_logins_total",
                Help: "Total successful logins.",
        })

        // AuthFailedLogins counts credential failures. No email or other
        // user-controlled value becomes a label: cardinality stays bounded.
        AuthFailedLogins = promauto.NewCounter(prometheus.CounterOpts{
                Name: "auth_failed_logins_total",
                Help: "Total login attempts rejected for invalid credentials.",
        })

        // IngredientsCreated counts ingredients successfully created
        // (POST /api/ingredients -> 201). Incremented by the ingredient service.
        IngredientsCreated = promauto.NewCounter(prometheus.CounterOpts{
                Name: "ingredients_created_total",
                Help: "Total ingredients created.",
        })

        // InventoryCreated counts inventory stock rows successfully created
        // (POST /api/inventory -> 201). Incremented by the inventory service.
        InventoryCreated = promauto.NewCounter(prometheus.CounterOpts{
                Name: "inventory_created_total",
                Help: "Total inventory items created.",
        })

        // PresentationsCreated counts supplier presentations successfully
        // created (POST /api/admin/presentations -> 201). Incremented by the
        // presentation service.
        PresentationsCreated = promauto.NewCounter(prometheus.CounterOpts{
                Name: "presentations_created_total",
                Help: "Total supplier presentations created.",
        })

        // UnitsCreated counts catalog units successfully created
        // (POST /api/units -> 201). Incremented by the unit service.
        UnitsCreated = promauto.NewCounter(prometheus.CounterOpts{
                Name: "units_created_total",
                Help: "Total units created.",
        })

        // RecipesCreated counts recipes successfully created
        // (POST /api/recipes -> 201). Incremented by the recipe service.
        RecipesCreated = promauto.NewCounter(prometheus.CounterOpts{
                Name: "recipes_created_total",
                Help: "Total recipes created.",
        })
)

// ---- Cache metrics (phase 8: cache-aside) ----

var (
        // cacheHits counts cache-aside lookups served from memory, by catalog.
        // hits / (hits + misses) is the hit ratio the cache dashboard plots.
        cacheHits = promauto.NewCounterVec(prometheus.CounterOpts{
                Name: "cache_hits_total",
                Help: "Cache-aside lookups served from memory, by catalog.",
        }, []string{"catalog"})

        // cacheMisses counts lookups that had to go to the database. The cache
        // package increments both, so a service never forgets to instrument a
        // read path.
        cacheMisses = promauto.NewCounterVec(prometheus.CounterOpts{
                Name: "cache_misses_total",
                Help: "Cache-aside lookups that missed and were served by the database, by catalog.",
        }, []string{"catalog"})
)

// CacheHit records one cache-aside lookup served from memory. Called by
// the cache package itself.
func CacheHit(catalog string) { cacheHits.WithLabelValues(catalog).Inc() }

// CacheMiss records one cache-aside lookup that went to the database.
func CacheMiss(catalog string) { cacheMisses.WithLabelValues(catalog).Inc() }

// ---- Database pool metrics ----

type poolCollector struct{}

var (
        descPoolConns = prometheus.NewDesc(
                "db_pool_connections",
                "pgx connection pool connections by state.",
                []string{"state"}, nil,
        )
        descPoolMax = prometheus.NewDesc(
                "db_pool_max_connections",
                "Maximum number of connections the pgx pool may open.",
                nil, nil,
        )
)

func (poolCollector) Describe(ch chan<- *prometheus.Desc) {
        ch <- descPoolConns
        ch <- descPoolMax
}

func (poolCollector) Collect(ch chan<- prometheus.Metric) {
        if db.Pool == nil {
                return
        }

        s := db.Pool.Stat()
        for state, value := range map[string]int32{
                "total":    s.TotalConns(),
                "idle":     s.IdleConns(),
                "acquired": s.AcquiredConns(),
        } {
                ch <- prometheus.MustNewConstMetric(descPoolConns,
                        prometheus.GaugeValue, float64(value), state)
        }
        ch <- prometheus.MustNewConstMetric(descPoolMax,
                prometheus.GaugeValue, float64(s.MaxConns()))
}

// ---- Database query metrics ----

var (
        // dbQueriesTotal counts every SQL statement executed through the pgx
        // pool, errors included: it measures what the application asked the
        // database to do, not what succeeded (failures are already visible in
        // the logs and in the HTTP 5xx rate).
        dbQueriesTotal = promauto.NewCounter(prometheus.CounterOpts{
                Name: "db_queries_total",
                Help: "SQL statements executed through the pgx pool (errors included).",
        })

        // dbQueryDuration observes the wall time of each statement, so
        // histogram_quantile() yields p50/p95 of the queries behind a slow
        // endpoint.
        dbQueryDuration = promauto.NewHistogram(prometheus.HistogramOpts{
                Name:    "db_query_duration_seconds",
                Help:    "Wall time of each SQL statement executed through the pgx pool.",
                Buckets: []float64{.0005, .001, .0025, .005, .01, .025, .05, .1, .25, .5, 1},
        })
)

// ObserveDBQuery records one completed statement. The db package cannot
// call this directly (metrics already imports db for the pool collector,
// so db importing metrics would be a cycle): the tracer hands its durations
// over through db.SetQueryObserver, wired up in init below.
func ObserveDBQuery(d time.Duration) {
        dbQueriesTotal.Inc()
        dbQueryDuration.Observe(d.Seconds())
}

func init() {
        prometheus.MustRegister(poolCollector{})
        db.SetQueryObserver(ObserveDBQuery)
}
