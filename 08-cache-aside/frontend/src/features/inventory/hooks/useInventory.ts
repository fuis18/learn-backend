import { useQuery, useQueryClient } from "@tanstack/react-query";
import { queryError } from "@/lib/queries";
import { listInventory } from "../api/inventory.api";
import type { Inventory } from "../types/inventory.types";

const EMPTY_INVENTORY: Inventory[] = [];

interface UseInventoryOptions {
  /** False keeps the query idle until its first consumer needs it (the
   *  import dialog fetches the catalog only when it opens). */
  enabled?: boolean;
}

const useInventory = ({ enabled = true }: UseInventoryOptions = {}) => {
  const queryClient = useQueryClient();

  const { data, isLoading, isFetching, error, refetch } = useQuery({
    queryKey: ["inventory"],
    queryFn: listInventory,
    enabled,
  });

  // Refetch the ["inventory"] query after a mutation (import, create, delete).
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
