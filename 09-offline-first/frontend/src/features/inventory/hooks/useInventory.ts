import { useQuery, useQueryClient } from "@tanstack/react-query";
import { listInventory } from "../api/inventory.api";
import type { Inventory } from "../types/inventory.types";

const EMPTY_INVENTORY: Inventory[] = [];

const useInventory = () => {
  const queryClient = useQueryClient();

  const { data, isLoading, isFetching, error, refetch } = useQuery({
    queryKey: ["inventory"],
    queryFn: listInventory,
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
    error,
    // actions
    reloadAll,
    refetch,
  };
};

export default useInventory;
