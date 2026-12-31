// Classifies an intercepted request before any I/O happens. Pure: the
// decision depends only on the request and the current origin, so the
// table below is unit-testable without a Service Worker.

export type RouteKind =
  /** Full page load: network first, the app shell is the offline fallback. */
  | "navigation"
  /** Same-origin static file (content-hashed, immutable): cache first. */
  | "asset"
  /** GET /api/*: network first, the saved answer is the offline fallback. */
  | "api-read"
  /** Anything the worker must not touch. */
  | "passthrough";

/** The subset of Request this module reads (the Request constructor
 * refuses mode "navigate", so tests pass plain objects). */
export interface RequestLike {
  url: string;
  method?: string;
  mode?: string;
}

export function classify(request: RequestLike, origin: string): RouteKind {
  // Cross-origin (future CDN, external services): not ours to cache.
  if (new URL(request.url).origin !== origin) return "passthrough";

  // Writes are never cached — the choke point (apiMutation) owns them.
  // HEAD/OPTIONS fall here too: only plain GETs are worth saving.
  if ((request.method ?? "GET").toUpperCase() !== "GET") return "passthrough";

  if (request.mode === "navigate") return "navigation";

  const { pathname } = new URL(request.url);
  if (pathname === "/api" || pathname.startsWith("/api/")) {
    // The connectivity heartbeat must always reach the real server: a
    // saved "up" would keep the banner quiet while the backend is down.
    if (pathname === "/api/health") return "passthrough";
    return "api-read";
  }

  return "asset";
}
