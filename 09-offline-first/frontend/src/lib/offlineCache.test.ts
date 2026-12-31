import { afterEach, describe, expect, it, vi } from "vitest";

import { API_CACHE_NAME, clearApiDataCache, isGatewayFailure } from "./offlineCache";

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("isGatewayFailure", () => {
  // The proxies in front of the backend: nginx answers 502 when the
  // backend container is down, vite (dev and preview) answers 500 on
  // ECONNREFUSED, and 503/504 are the other "upstream unreachable"
  // answers a proxy can produce.
  it.each([500, 502, 503, 504])("treats %s as the backend being unreachable", (status) => {
    expect(isGatewayFailure(status)).toBe(true);
  });

  // Everything else is a real answer from the backend: a 401 must still
  // end the session, a 404 must still be a 404, a 200 is the truth.
  it.each([200, 201, 204, 400, 401, 403, 404, 409, 422, 429, 501])(
    "keeps %s as a real answer",
    (status) => {
      expect(isGatewayFailure(status)).toBe(false);
    },
  );
});

describe("clearApiDataCache", () => {
  it("deletes the api-data cache when a Cache API exists", async () => {
    const remove = vi.fn().mockResolvedValue(true);
    vi.stubGlobal("caches", { delete: remove });

    await clearApiDataCache();

    expect(remove).toHaveBeenCalledWith(API_CACHE_NAME);
  });

  it("does nothing where there is no Cache API (jsdom)", async () => {
    vi.stubGlobal("caches", undefined);

    await expect(clearApiDataCache()).resolves.toBeUndefined();
  });

  it("swallows a failing delete: clearing is best-effort", async () => {
    vi.stubGlobal("caches", {
      delete: vi.fn().mockRejectedValue(new Error("storage blocked")),
    });

    await expect(clearApiDataCache()).resolves.toBeUndefined();
  });
});
