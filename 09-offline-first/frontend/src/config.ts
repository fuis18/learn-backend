export const CONFIG = {
  LIMIT: 10,
  /** Heartbeat while the API is healthy. */
  HEALTH_CHECK_INTERVAL_MS: 30_000,
  /** First retry after the API becomes unreachable. */
  HEALTH_RETRY_INTERVAL_MS: 5_000,
  /** Cap for the exponential retry while the API is down. */
  HEALTH_MAX_RETRY_INTERVAL_MS: 30_000,
};

export const CURRENCY_FORMATTERS = {
  USD: new Intl.NumberFormat("en-US", {
    style: "currency",
    currency: "USD",
  }),
  EUR: new Intl.NumberFormat("de-DE", {
    style: "currency",
    currency: "EUR",
  }),
  PEN: new Intl.NumberFormat("es-PE", {
    style: "currency",
    currency: "PEN",
  }),
} as const;
