import { useQuery } from "@tanstack/react-query";
import { queryError } from "@/lib/queries";
import { listInventoryByIngredient } from "../api/inventory.api";
import type { Inventory } from "../types/inventory.types";

const EMPTY_INVENTORY: Inventory[] = [];

// The presentations of one ingredient, fetched on demand. The key lives under
// ["inventory", …] so every inventory mutation (which invalidates the
// ["inventory"] prefix) refreshes the opened accordions too.
//
// staleTime keeps a hover prefetch useful: expanding the row right after the
// pointer passed over it reads the prefetched data instead of fetching again.
export const ingredientInventoryQuery = (ingredientId: number) => ({
  queryKey: ["inventory", "ingredient", ingredientId] as const,
  queryFn: () => listInventoryByIngredient(ingredientId),
  staleTime: 30_000,
});

const useIngredientInventory = (ingredientId: number) => {
  const { data, isLoading, isFetching, error, refetch } = useQuery(
    ingredientInventoryQuery(ingredientId),
  );

  return {
    inventory: data ?? EMPTY_INVENTORY,
    isLoading,
    isFetching,
    // A failed refetch keeps `data`: show the rows, not "Couldn't load".
    error: queryError(data, error),
    refetch,
  };
};

export default useIngredientInventory;
