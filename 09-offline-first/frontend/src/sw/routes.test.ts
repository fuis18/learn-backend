import { describe, expect, it } from "vitest";

import { classify } from "./routes";

const ORIGIN = "https://localhost";

const at = (path: string, extra: { method?: string; mode?: string } = {}) => ({
  url: `${ORIGIN}${path}`,
  ...extra,
});

describe("classify", () => {
  it("routes page loads to navigation", () => {
    expect(classify(at("/", { mode: "navigate" }), ORIGIN)).toBe("navigation");
    expect(classify(at("/recipes", { mode: "navigate" }), ORIGIN)).toBe(
      "navigation",
    );
  });

  it("routes same-origin static files to asset", () => {
    expect(classify(at("/assets/index-Bx1y2.js"), ORIGIN)).toBe("asset");
    expect(classify(at("/favicon.svg"), ORIGIN)).toBe("asset");
    // Anything that merely starts with "api" is not the API.
    expect(classify(at("/apixyz"), ORIGIN)).toBe("asset");
  });

  it("routes API reads to api-read, query strings included", () => {
    expect(classify(at("/api/products"), ORIGIN)).toBe("api-read");
    expect(classify(at("/api/admin/sale-reports"), ORIGIN)).toBe("api-read");
    expect(classify(at("/api/inventory/quote?supplierId=1"), ORIGIN)).toBe(
      "api-read",
    );
    expect(classify(at("/api"), ORIGIN)).toBe("api-read");
  });

  it("never classifies the health heartbeat as cacheable", () => {
    // A saved "up" would keep the connectivity banner quiet while the
    // backend is actually down.
    expect(classify(at("/api/health"), ORIGIN)).toBe("passthrough");
    expect(classify(at("/api/health?full=1"), ORIGIN)).toBe("passthrough");
  });

  it("passes every write through untouched", () => {
    for (const method of ["POST", "PUT", "PATCH", "DELETE", "HEAD"]) {
      expect(classify(at("/api/products", { method }), ORIGIN)).toBe(
        "passthrough",
      );
    }
  });

  it("passes cross-origin requests through", () => {
    expect(classify({ url: "https://evil.example/api/products" }, ORIGIN)).toBe(
      "passthrough",
    );
    expect(classify({ url: "https://cdn.example/assets/app.js" }, ORIGIN)).toBe(
      "passthrough",
    );
  });
});
