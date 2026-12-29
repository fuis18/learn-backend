import { afterEach, describe, expect, it, vi } from "vitest";

import { apiFetch, apiMutation, configureInvalidation } from "./api";

afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  configureInvalidation(() => {});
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

    await expect(apiFetch("/products")).rejects.toMatchObject({
      name: "ApiError",
      kind: "network",
      status: 0,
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

describe("apiMutation", () => {
  it("invalidates the declared keys after a successful mutation", async () => {
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse({ id: 1 }, 201));
    vi.stubGlobal("fetch", fetchMock);
    const invalidate = vi.fn();
    configureInvalidation(invalidate);

    await expect(
      apiMutation("/sales", {
        method: "POST",
        body: { total: 10 },
        invalidates: [["products"]],
      }),
    ).resolves.toEqual({ id: 1 });

    expect(fetchMock).toHaveBeenCalledWith(
      "/api/sales",
      expect.objectContaining({
        method: "POST",
        body: JSON.stringify({ total: 10 }),
      }),
    );
    expect(invalidate).toHaveBeenCalledWith([["products"]]);
  });

  it("invalidates nothing when the mutation fails", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(jsonResponse({ error: "conflict" }, 409)),
    );
    const invalidate = vi.fn();
    configureInvalidation(invalidate);

    await expect(
      apiMutation("/sales", {
        method: "POST",
        body: { total: 10 },
        invalidates: [["products"]],
      }),
    ).rejects.toMatchObject({ status: 409, message: "conflict" });

    expect(invalidate).not.toHaveBeenCalled();
  });
});
