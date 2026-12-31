import { afterEach, describe, expect, it, vi } from "vitest";

import { API_CACHE_NAME, clearApiDataCache } from "./offlineCache";

afterEach(() => {
  vi.unstubAllGlobals();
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
