import { apiFetch, apiMutation } from "@/lib/api";
import type {
  Recipe,
  RecipeImportItem,
  RecipeImportResult,
  RecipeInput,
} from "../types/recipes.types";

const RESOURCE = "/recipes";

// GET /api/recipes
export const listRecipes = () => apiFetch<Recipe[]>(RESOURCE);

// GET /api/recipes?like=pan → recipes whose name contains "pan" (server caps at 20)
export const getRecipeByLike = (name: string) =>
  apiFetch<Recipe[]>(`${RESOURCE}?like=${encodeURIComponent(name)}`);

// GET /api/recipes/{id}
export const getRecipe = (id: number) => apiFetch<Recipe>(`${RESOURCE}/${id}`);

// POST /api/recipes → 201
export const createRecipe = (data: RecipeInput) =>
  apiMutation<Recipe>(RESOURCE, {
    method: "POST",
    body: data,
    invalidates: [["recipes"]],
  });

// POST /api/recipes with { values } → 200 with the counts of the whole batch.
// Recipes and their subrecipe references travel in one request; the backend
// validates the batch and writes it in a single transaction.
export const importRecipes = (values: RecipeImportItem[]) =>
  apiMutation<RecipeImportResult>(RESOURCE, {
    method: "POST",
    body: { values },
    invalidates: [["recipes"]],
  });

// PUT /api/recipes/{id} → replaces the whole recipe
export const updateRecipe = (id: number, data: RecipeInput) =>
  apiMutation<Recipe>(`${RESOURCE}/${id}`, {
    method: "PUT",
    body: data,
    invalidates: [["recipes"]],
  });

// DELETE /api/recipes/{id} → 204
export const deleteRecipe = (id: number) =>
  apiMutation<void>(`${RESOURCE}/${id}`, {
    method: "DELETE",
    invalidates: [["recipes"]],
  });
