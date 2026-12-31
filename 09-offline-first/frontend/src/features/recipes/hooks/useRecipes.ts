import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { queryError } from "@/lib/queries";
import {
  createRecipe as createRecipeApi,
  deleteRecipe as deleteRecipeApi,
  listRecipes,
  updateRecipe as updateRecipeApi,
} from "../api/recipes.api";
import type { Recipe, RecipeInput } from "../types/recipes.types";

const EMPTY_RECIPES: Recipe[] = [];

const useRecipes = () => {
  const { data, isLoading, isFetching, error, refetch } = useQuery({
    queryKey: ["recipes"],
    queryFn: listRecipes,
  });

  const recipes = data ?? EMPTY_RECIPES;
  const [selectedId, setSelectedId] = useState<number | null>(null);
  const autoSelected = useRef(false);

  const selectedRecipe = useMemo(
    () => recipes.find((recipe) => recipe.id === selectedId) ?? null,
    [recipes, selectedId],
  );

  // Select the first recipe once the initial list arrives. Later a null
  // selectedId means "new recipe", so it must not be overridden.
  useEffect(() => {
    if (!autoSelected.current && recipes.length > 0) {
      autoSelected.current = true;
      setSelectedId(recipes[0].id);
    }
  }, [recipes]);

  // If the selected recipe disappears, keep the detail panel in a valid state.
  useEffect(() => {
    if (
      selectedId !== null &&
      !recipes.some((recipe) => recipe.id === selectedId)
    ) {
      setSelectedId(recipes[0]?.id ?? null);
    }
  }, [recipes, selectedId]);

  const selectRecipe = useCallback((id: number) => {
    setSelectedId(id);
  }, []);

  const startCreate = useCallback(() => {
    setSelectedId(null);
  }, []);

  const createRecipe = useCallback(async (input: RecipeInput) => {
    const recipe = await createRecipeApi(input);
    setSelectedId(recipe.id);
  }, []);

  const updateRecipe = useCallback(async (id: number, input: RecipeInput) => {
    await updateRecipeApi(id, input);
  }, []);

  const deleteRecipe = useCallback(async (id: number) => {
    await deleteRecipeApi(id);
  }, []);

  return {
    recipes,
    selectedId,
    selectedRecipe,
    isLoading,
    isFetching,
    // A failed refetch keeps `data`: show the rows, not "Couldn't load".
    error: queryError(data, error),
    selectRecipe,
    startCreate,
    createRecipe,
    updateRecipe,
    deleteRecipe,
    refetch,
  };
};

export default useRecipes;
