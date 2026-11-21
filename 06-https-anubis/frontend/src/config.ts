export const CONFIG = {
  LIMIT: 10,
  TOKEN: "123456",
  GITHUB_PROFILE_URL: "https://github.com/fuis18/",
  GITHUB_REPO_URL: "https://github.com/fuis18/learn-backend-go/",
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
