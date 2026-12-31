// Service Worker entry: the only file that touches real worker globals.
// Everything it decides lives in routes.ts (classification) and
// strategies.ts (what to fetch and what to save), both unit tested.
//
// Built as the LAST step of `pnpm build` (vite.config.sw.ts), which
// replaces the two declares below with the real precache list and a
// content hash of dist/.

import { classify } from "./routes";
import {
  handleApiRead,
  handleAsset,
  handleNavigation,
  type SwDeps,
} from "./strategies";
import { API_CACHE_NAME, SHELL_CACHE_PREFIX } from "@/lib/offlineCache";

/** Root-relative URLs of every file vite emitted (index.html, assets/*, favicon…). */
declare const __PRECACHE_MANIFEST__: string;
/** Content hash of dist: a new deploy → a new shell cache, old ones die on activate. */
declare const __SW_VERSION__: string;

// Injected as JSON text, not as an array literal: an array constant can
// be re-encoded by the minifier as "a,b,c".split(","), which would
// corrupt any filename containing a comma. JSON.parse always yields the
// exact list that was written at build time.
const PRECACHE_URLS: string[] = JSON.parse(__PRECACHE_MANIFEST__);

// lib.webworker types `self` as WorkerGlobalScope; the overloads this
// file needs (fetch/install/activate) live on ServiceWorkerGlobalScope.
const sw = self as unknown as ServiceWorkerGlobalScope;

const SHELL_CACHE = `${SHELL_CACHE_PREFIX}${__SW_VERSION__}`;

// Opened at module scope, not in install(): install only runs when the
// version changes, but a cold start of an already-installed worker must
// find the caches too — and the module always evaluates before the
// first fetch event of that session.
const shellCache = caches.open(SHELL_CACHE);
const apiCache = caches.open(API_CACHE_NAME);

async function deps(): Promise<SwDeps> {
  return {
    fetch: (request) => fetch(request),
    shell: await shellCache,
    api: await apiCache,
  };
}

sw.addEventListener("install", (event) => {
  event.waitUntil(
    (async () => {
      const cache = await shellCache;
      // addAll is atomic: one failing request fails the whole install
      // and the previous worker keeps serving instead of activating a
      // half-empty shell. The URLs come from dist, so they all exist;
      // this runs right after a page load that just passed the reverse
      // proxy challenge, so its cookie is present.
      await cache.addAll(PRECACHE_URLS);
    })(),
  );
});

sw.addEventListener("activate", (event) => {
  event.waitUntil(
    (async () => {
      const names = await caches.keys();
      await Promise.all(
        names
          // Only old SHELLS are dropped: api-data intentionally survives
          // deploys (see API_CACHE_NAME) and is cleared on logout instead.
          .filter(
            (name) => name.startsWith(SHELL_CACHE_PREFIX) && name !== SHELL_CACHE,
          )
          .map((name) => caches.delete(name)),
      );
      // Take over the first page without forcing a reload (no
      // skipWaiting: a mid-session swap would pull assets from under a
      // tab that still runs the previous build).
      await sw.clients.claim();
    })(),
  );
});

sw.addEventListener("fetch", (event) => {
  const kind = classify(event.request, sw.location.origin);
  // Writes, /api/health, cross-origin: never enter the caching logic.
  if (kind === "passthrough") return;

  // respondWith must be called synchronously; the async work happens
  // inside the promise it receives.
  event.respondWith(
    (async () => {
      const d = await deps();
      switch (kind) {
        case "navigation":
          return handleNavigation(event.request, d);
        case "asset":
          return handleAsset(event.request, d);
        case "api-read":
          return handleApiRead(event.request, d);
      }
    })(),
  );
});
