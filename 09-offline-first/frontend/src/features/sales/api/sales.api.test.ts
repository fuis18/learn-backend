import { afterEach, describe, expect, it, vi } from "vitest";

import { configureInvalidation } from "@/lib/api";
import { createSale } from "./sales.api";

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  configureInvalidation(() => {});
});

describe("sales.api mutations", () => {
  it("createSale declares its invalidation through the data layer", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(jsonResponse({ id: 1 }, 201)),
    );
    const invalidate = vi.fn();
    configureInvalidation(invalidate);

    await createSale({
      total: 10,
      items: [{ product_id: 1, quantity: 1, price: 10 }],
    });

    // The stock changed server-side: the products query is the only one
    // that must refetch. The component no longer knows about this.
    expect(invalidate).toHaveBeenCalledWith([["products"]]);
  });

  it("does not invalidate when the sale is rejected", async () => {
    vi.stubGlobal(
      "fetch",
      vi
        .fn()
        .mockResolvedValue(jsonResponse({ error: "insufficient stock" }, 409)),
    );
    const invalidate = vi.fn();
    configureInvalidation(invalidate);

    await expect(
      createSale({
        total: 10,
        items: [{ product_id: 1, quantity: 5, price: 10 }],
      }),
    ).rejects.toMatchObject({ status: 409 });

    expect(invalidate).not.toHaveBeenCalled();
  });
});
