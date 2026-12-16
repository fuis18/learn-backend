import { useQuery, useQueryClient } from "@tanstack/react-query";
import { listInventory, listInventoryBySupplier } from "../api/inventory.api";
import type { Inventory } from "../types/inventory.types";

const EMPTY_INVENTORY: Inventory[] = [];

/**
 * The purchase offers catalog. Without a supplierId it loads every offer
 * (the ingredients accordion filters its slice client-side); with one it
 * asks the API for that supplier's offers only, which is what the suppliers
 * accordion does per expanded row.
 */
const useInventory = (supplierId?: number) => {
  const queryClient = useQueryClient();

  const { data, isLoading, isFetching, error, refetch } = useQuery({
    queryKey: ["inventory", supplierId ?? "all"],
    queryFn: () =>
      supplierId ? listInventoryBySupplier(supplierId) : listInventory(),
  });

  // Refetch the ["inventory"] queries after a mutation (create, delete,
  // stock or supplier change): the key prefix matches every supplier slice.
  const reloadAll = async () => {
    await queryClient.invalidateQueries({ queryKey: ["inventory"] });
  };

  return {
    // data
    inventory: data ?? EMPTY_INVENTORY,
    isLoading,
    isFetching,
    error,
    // actions
    reloadAll,
    refetch,
  };
};

export default useInventory;
