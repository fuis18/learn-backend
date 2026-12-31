/**
 * Registers the Service Worker (production only).
 *
 * In dev there is no dist/sw.js — the worker is built as the last step
 * of `pnpm build` — so registering it would 404 and log a confusing
 * error on every reload. Each origin (localhost, admin.localhost)
 * registers its own worker: the caches live per origin, exactly like
 * the sessions do.
 */
export function registerServiceWorker(): void {
  if (!import.meta.env.PROD) return;
  if (!("serviceWorker" in navigator)) return;

  // type: "module" matches the ES output of vite.config.sw.ts.
  void navigator.serviceWorker
    .register("/sw.js", { type: "module" })
    .catch((error: unknown) => {
      // A failed registration must never break the app: it simply runs
      // without offline support (and without cached reads).
      console.warn("[sw] registration failed", error);
    });
}
