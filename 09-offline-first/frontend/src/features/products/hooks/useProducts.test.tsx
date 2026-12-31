import type { ReactNode } from "react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import * as productsApi from "../api/products.api";
import useProducts from "./useProducts";
import type { Product } from "../types/products.types";

vi.mock("../api/products.api", () => ({
  listProducts: vi.fn(),
}));

const mocked = vi.mocked(productsApi.listProducts);

const keyboard: Product = {
  id: 1,
  code: "1001",
  name: "Keyboard",
  price: 50.5,
  stock: 3,
  items: [],
};

function setup() {
  const queryClient = new QueryClient({
    defaultOptions: {
      // gcTime 0 would collect the entry as soon as the hook unmounts, which
      // would hide exactly the cached data this test is about.
      queries: { retry: false, gcTime: Infinity },
    },
  });
  const wrapper = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
  );
  return { queryClient, wrapper };
}

// A failed refetch must not throw away rows the cache still holds: the
// connectivity banner invalidates every query when the server comes back,
// and one more failure would otherwise blank the whole UI behind
// "Couldn't load products".
describe("useProducts error", () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it("surfaces the error when there is nothing cached", async () => {
    mocked.mockRejectedValue(new Error("server down"));
    const { wrapper } = setup();

    const { result } = renderHook(() => useProducts(), { wrapper });

    // react-query notifies on a scheduled batch, not synchronously: the
    // default 1s waitFor can lose the race on a loaded machine.
    await waitFor(() => expect(result.current.error).not.toBeNull(), {
      timeout: 5000,
    });
    expect(result.current.error?.message).toBe("server down");
    expect(result.current.products).toEqual([]);
  });

  it("keeps the cached rows when a refetch fails", async () => {
    mocked.mockResolvedValue([keyboard]);
    const { wrapper } = setup();

    let renders = 0;
    const { result } = renderHook(() => {
      renders += 1;
      return useProducts();
    }, { wrapper });
    await waitFor(() => expect(result.current.products).toHaveLength(1));
    const rendersBeforeFailure = renders;

    mocked.mockRejectedValue(new Error("server down"));
    await act(async () => {
      await result.current.refetch();
    });
    // The observer notifies on a scheduled batch: wait until the hook has
    // actually reacted to the failure, otherwise the expectations below
    // would run against the pre-failure render.
    await waitFor(() => expect(renders).toBeGreaterThan(rendersBeforeFailure), {
      timeout: 5000,
    });

    expect(result.current.error).toBeNull();
    expect(result.current.products).toEqual([keyboard]);
  });
});
