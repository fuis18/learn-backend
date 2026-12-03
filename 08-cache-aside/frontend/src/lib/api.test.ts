import { afterEach, describe, expect, it, vi } from "vitest";

import {
  API_REACHABLE_EVENT,
  API_UNREACHABLE_EVENT,
  apiFetch,
} from "./api";

afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

describe("apiFetch", () => {
  it("normalizes a network failure into an ApiError", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockRejectedValue(new TypeError("Failed to fetch")),
    );

    const listener = vi.fn();
    window.addEventListener(API_UNREACHABLE_EVENT, listener);

    await expect(apiFetch("/products")).rejects.toMatchObject({
      name: "ApiError",
      kind: "network",
      status: 0,
      message:
        "Unable to reach the server. Check your connection and try again.",
    });
    expect(listener).toHaveBeenCalledTimes(1);

    window.removeEventListener(API_UNREACHABLE_EVENT, listener);
  });

  it("emits api:unreachable when the server answers 5xx", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(jsonResponse({ error: "down" }, 502)),
    );

    const listener = vi.fn();
    window.addEventListener(API_UNREACHABLE_EVENT, listener);

    await expect(apiFetch("/products")).rejects.toMatchObject({
      kind: "http",
      status: 502,
    });
    expect(listener).toHaveBeenCalledTimes(1);

    window.removeEventListener(API_UNREACHABLE_EVENT, listener);
  });

  it("emits api:reachable for a successful response", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(jsonResponse([{ id: 1 }])),
    );

    const listener = vi.fn();
    window.addEventListener(API_REACHABLE_EVENT, listener);

    await expect(apiFetch("/products")).resolves.toEqual([{ id: 1 }]);
    expect(listener).toHaveBeenCalledTimes(1);

    window.removeEventListener(API_REACHABLE_EVENT, listener);
  });

  it("rejects with a parse error when a 2xx body is not JSON", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        new Response("<html>not json</html>", {
          status: 200,
          headers: { "Content-Type": "text/html" },
        }),
      ),
    );

    await expect(apiFetch("/products")).rejects.toMatchObject({
      name: "ApiError",
      kind: "parse",
      status: 200,
    });
  });

  it("keeps the backend message on 4xx", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(jsonResponse({ error: "bad request" }, 400)),
    );

    await expect(apiFetch("/products")).rejects.toMatchObject({
      name: "ApiError",
      status: 400,
      message: "bad request",
    });
  });
});
