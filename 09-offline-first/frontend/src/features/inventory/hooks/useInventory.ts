import { useQuery, useQueryClient } from "@tanstack/react-query";
import { queryError } from "@/lib/queries";
import { listInventory, listInventoryBySupplier } from "../api/inventory.api";
import type { Inventory } from "../types/inventory.types";

const EMPTY_INVENTORY: Inventory[] = [];

// staleTime keeps a hover prefetch useful: opening the row right after the
// pointer passed over it reads the prefetched data instead of fetching again.
const PREFETCH_FRESH_MS = 30_000;

/** The offers of one supplier (the suppliers accordion panel). */
export const supplierInventoryQuery = (supplierId: number) => ({
  queryKey: ["inventory", supplierId] as const,
  queryFn: () => listInventoryBySupplier(supplierId),
  staleTime: PREFETCH_FRESH_MS,
});

/**
 * The purchase offers catalog. Without a supplierId it loads every offer
 * (the exports and the backups); with one it asks the API for that
 * supplier's offers only, which is what the suppliers accordion does per
 * expanded row.
 */
const useInventory = (supplierId?: number) => {
  const queryClient = useQueryClient();

  const { data, isLoading, isFetching, error, refetch } = useQuery({
    // The same key supplierInventoryQuery builds, so a hover prefetch fills
    // the entry the panels read.
    queryKey: ["inventory", supplierId ?? "all"] as const,
    queryFn: () =>
      supplierId ? listInventoryBySupplier(supplierId) : listInventory(),
    staleTime: PREFETCH_FRESH_MS,
  });

  // Refetch the ["inventory"] queries after a mutation (create, delete,
  // stock or supplier change): the key prefix matches every supplier and
  // ingredient slice.
  const reloadAll = async () => {
    await queryClient.invalidateQueries({ queryKey: ["inventory"] });
  };

  return {
    // data
    inventory: data ?? EMPTY_INVENTORY,
    isLoading,
    isFetching,
    // A failed refetch keeps `data`: show the rows, not "Couldn't load".
    error: queryError(data, error),
    // actions
    reloadAll,
    refetch,
  };
};

export default useInventory;
