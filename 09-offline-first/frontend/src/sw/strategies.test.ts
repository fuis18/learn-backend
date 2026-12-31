import { describe, expect, it, vi } from "vitest";

import { API_SOURCE_HEADER } from "@/lib/offlineCache";
import {
  handleApiRead,
  handleAsset,
  handleNavigation,
  type CacheLike,
  type SwDeps,
} from "./strategies";

const ORIGIN = "http://localhost";

const req = (path: string) => new Request(`${ORIGIN}${path}`);

const json = (body: unknown, status = 200) =>
  new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });

const networkDown = () => new TypeError("Failed to fetch");

/** In-memory Cache API stand-in: keys are absolute URLs, like the real one. */
function memoryCache(seeded: Record<string, Response> = {}) {
  const store = new Map(Object.entries(seeded));
  const key = (request: RequestInfo | URL) =>
    typeof request === "string"
      ? new URL(request, ORIGIN).href
      : request instanceof URL
        ? request.href
        : request.url;

  const cache: CacheLike = {
    match: vi.fn(async (request) => store.get(key(request))?.clone()),
    put: vi.fn(async (request, response) => {
      store.set(key(request), response);
    }),
  };
  return { store, cache };
}

/** A strategy harness: the mocked fetch plus both caches, exposed for assertions. */
function harness(
  fetchImpl: (request: Request) => Promise<Response>,
  shell = memoryCache(),
  api = memoryCache(),
) {
  const fetchMock = vi.fn(fetchImpl);
  const deps: SwDeps = { fetch: fetchMock, shell: shell.cache, api: api.cache };
  return { deps, fetchMock, shell, api };
}

describe("handleNavigation", () => {
  it("answers from the network without touching the shell", async () => {
    const fresh = new Response("page");
    const { deps, shell } = harness(() => Promise.resolve(fresh));

    await expect(handleNavigation(req("/"), deps)).resolves.toBe(fresh);
    expect(shell.cache.match).not.toHaveBeenCalled();
  });

  it("falls back to the precached shell when the network fails", async () => {
    const shell = memoryCache({
      [`${ORIGIN}/index.html`]: new Response("<div id='root'>"),
    });
    const { deps } = harness(() => Promise.reject(networkDown()), shell);

    const served = await handleNavigation(req("/recipes"), deps);
    expect(await served.text()).toBe("<div id='root'>");
  });

  it("rethrows when the network fails and no shell is cached", async () => {
    const { deps } = harness(() => Promise.reject(networkDown()));

    await expect(handleNavigation(req("/"), deps)).rejects.toThrow(
      "Failed to fetch",
    );
  });
});

describe("handleAsset", () => {
  it("serves a cached asset without touching the network", async () => {
    const shell = memoryCache({
      [`${ORIGIN}/assets/app.js`]: new Response("console.log(1)"),
    });
    const { deps, fetchMock } = harness(
      () => Promise.reject(networkDown()),
      shell,
    );

    const served = await handleAsset(req("/assets/app.js"), deps);
    expect(await served.text()).toBe("console.log(1)");
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("stores a 200 the first time and hits the cache afterwards", async () => {
    const { deps, fetchMock, shell } = harness(() =>
      Promise.resolve(new Response("js")),
    );

    await handleAsset(req("/assets/app.js"), deps);
    expect(shell.cache.put).toHaveBeenCalledTimes(1);

    // A second request is a hit: the network is not asked again.
    await handleAsset(req("/assets/app.js"), deps);
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });

  it("does not store a 404 (it must stay a 404 offline)", async () => {
    const { deps, shell } = harness(() =>
      Promise.resolve(new Response("gone", { status: 404 })),
    );

    const served = await handleAsset(req("/missing.svg"), deps);
    expect(served.status).toBe(404);
    expect(shell.cache.put).not.toHaveBeenCalled();
  });
});

describe("handleApiRead", () => {
  it("stores a 200 marked as cache and returns the network answer unmarked", async () => {
    const { deps, api } = harness(() => Promise.resolve(json({ id: 1 })));

    const served = await handleApiRead(req("/api/products"), deps);

    // The page must see the fresh answer as "network"…
    expect(served.headers.get(API_SOURCE_HEADER)).toBeNull();
    expect(api.cache.put).toHaveBeenCalledTimes(1);

    // …while the stored copy carries the marker the page reads offline.
    const stored = vi.mocked(api.cache.put).mock.calls[0][1];
    expect(stored.headers.get(API_SOURCE_HEADER)).toBe("cache");
  });

  it("does not store error answers", async () => {
    const { deps, api } = harness(() =>
      Promise.resolve(json({ error: "boom" }, 500)),
    );

    const served = await handleApiRead(req("/api/products"), deps);
    expect(served.status).toBe(500);
    expect(api.cache.put).not.toHaveBeenCalled();
  });

  it("does not store a 204 (cache.put refuses a null-body status)", async () => {
    const { deps, api } = harness(() =>
      Promise.resolve(new Response(null, { status: 204 })),
    );

    await handleApiRead(req("/api/products/1"), deps);
    expect(api.cache.put).not.toHaveBeenCalled();
  });

  it("serves the saved answer when the network fails", async () => {
    const api = memoryCache({
      [`${ORIGIN}/api/products`]: new Response(JSON.stringify([{ id: 1 }]), {
        headers: {
          "Content-Type": "application/json",
          [API_SOURCE_HEADER]: "cache",
        },
      }),
    });
    const { deps } = harness(() => Promise.reject(networkDown()), undefined, api);

    const served = await handleApiRead(req("/api/products"), deps);
    expect(await served.json()).toEqual([{ id: 1 }]);
    // The marker is how api.ts reports "this came from the cache".
    expect(served.headers.get(API_SOURCE_HEADER)).toBe("cache");
    expect(api.cache.match).toHaveBeenCalledWith(req("/api/products"), {
      ignoreVary: true,
    });
  });

  it("serves the saved answer when the proxy answers 502 (backend down)", async () => {
    // The backend container is stopped: nginx answers 502 for the API
    // while the network itself is perfectly fine.
    const api = memoryCache({
      [`${ORIGIN}/api/products`]: new Response(JSON.stringify([{ id: 1 }]), {
        headers: {
          "Content-Type": "application/json",
          [API_SOURCE_HEADER]: "cache",
        },
      }),
    });
    const { deps, fetchMock } = harness(
      () => Promise.resolve(new Response("bad gateway", { status: 502 })),
      undefined,
      api,
    );

    const served = await handleApiRead(req("/api/products"), deps);
    expect(await served.json()).toEqual([{ id: 1 }]);
    expect(served.headers.get(API_SOURCE_HEADER)).toBe("cache");
    // The failure is never stored: only a 200 becomes a fallback.
    expect(api.cache.put).not.toHaveBeenCalled();
    // The network WAS asked first — this is a fallback, not cache-first.
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });

  it.each([500, 502, 503, 504])(
    "returns a %s gateway failure untouched when nothing is saved",
    async (status) => {
      const { deps, api } = harness(() =>
        Promise.resolve(new Response("bad gateway", { status })),
      );

      // No fallback: the 5xx reaches the page, which reports the API as
      // unreachable instead of pretending the read succeeded.
      const served = await handleApiRead(req("/api/products"), deps);
      expect(served.status).toBe(status);
      expect(api.cache.put).not.toHaveBeenCalled();
    },
  );

  it("does not let a saved answer mask a real 401", async () => {
    const api = memoryCache({
      [`${ORIGIN}/api/products`]: new Response(JSON.stringify([{ id: 1 }]), {
        headers: { [API_SOURCE_HEADER]: "cache" },
      }),
    });
    const { deps } = harness(
      () => Promise.resolve(json({ error: "expired" }, 401)),
      undefined,
      api,
    );

    // Only a gateway failure may fall back: a 401 from the backend is a
    // real answer (the session is over) and must reach the page.
    const served = await handleApiRead(req("/api/products"), deps);
    expect(served.status).toBe(401);
    expect(served.headers.get(API_SOURCE_HEADER)).toBeNull();
  });

  it("rethrows when the network fails and nothing is saved", async () => {
    const { deps } = harness(() => Promise.reject(networkDown()));

    await expect(handleApiRead(req("/api/products"), deps)).rejects.toThrow(
      "Failed to fetch",
    );
  });

  it("still answers when the cache refuses the write", async () => {
    const api = memoryCache();
    api.cache.put = vi.fn().mockRejectedValue(new Error("quota exceeded"));
    const { deps } = harness(() => Promise.resolve(json({ id: 1 })), undefined, api);

    await expect(
      handleApiRead(req("/api/products"), deps),
    ).resolves.toMatchObject({ status: 200 });
  });
});
