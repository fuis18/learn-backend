import { describe, expect, it } from "vitest";

import { queryError } from "./queries";

describe("queryError", () => {
  it("surfaces the error when there is no data to show", () => {
    const error = new Error("server down");
    expect(queryError(undefined, error)).toBe(error);
  });

  it("keeps the cached data instead of the error", () => {
    expect(queryError([{ id: 1 }], new Error("server down"))).toBeNull();
  });

  it("returns null when the query simply has not failed", () => {
    expect(queryError(undefined, null)).toBeNull();
    expect(queryError([], null)).toBeNull();
  });
});
