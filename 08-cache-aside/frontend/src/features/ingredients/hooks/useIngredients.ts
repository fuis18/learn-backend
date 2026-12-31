import { useQuery, useQueryClient } from "@tanstack/react-query";
import { queryError } from "@/lib/queries";
import { listIngredients } from "../api/ingredients.api";
import type { Ingredient } from "../types/ingredients.types";

const EMPTY_INGREDIENTS: Ingredient[] = [];

const useIngredients = () => {
  const queryClient = useQueryClient();

  const { data, isLoading, isFetching, error, refetch } = useQuery({
    queryKey: ["ingredients"],
    queryFn: listIngredients,
  });

  const reloadAll = async () => {
    await queryClient.invalidateQueries({ queryKey: ["ingredients"] });
  };

  return {
    ingredients: data ?? EMPTY_INGREDIENTS,
    isLoading,
    isFetching,
    // A failed refetch keeps `data`: show the rows, not "Couldn't load".
    error: queryError(data, error),
    reloadAll,
    refetch,
  };
};

export default useIngredients;
