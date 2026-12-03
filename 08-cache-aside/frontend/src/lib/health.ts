const HEALTH_TIMEOUT_MS = 5_000;

/**
 * Pings the public health endpoint. It resolves to `false` on any failure
 * (timeout, offline, 503 when PostgreSQL is down) so the caller never has to
 * deal with an exception.
 */
export async function checkServerHealth(): Promise<boolean> {
  const controller = new AbortController();
  const timeout = setTimeout(() => controller.abort(), HEALTH_TIMEOUT_MS);

  try {
    const res = await fetch("/api/health", {
      method: "GET",
      credentials: "same-origin",
      headers: { Accept: "application/json" },
      signal: controller.signal,
    });
    return res.ok;
  } catch {
    return false;
  } finally {
    clearTimeout(timeout);
  }
}
