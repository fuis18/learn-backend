import { apiFetch } from "@/lib/api";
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
  apiFetch<Recipe>(RESOURCE, { method: "POST", body: JSON.stringify(data) });

// POST /api/recipes with { values } → 200 with the counts of the whole batch.
// Recipes and their subrecipe references travel in one request; the backend
// validates the batch and writes it in a single transaction.
export const importRecipes = (values: RecipeImportItem[]) =>
  apiFetch<RecipeImportResult>(RESOURCE, {
    method: "POST",
    body: JSON.stringify({ values }),
  });

// PUT /api/recipes/{id} → replaces the whole recipe
export const updateRecipe = (id: number, data: RecipeInput) =>
  apiFetch<Recipe>(`${RESOURCE}/${id}`, {
    method: "PUT",
    body: JSON.stringify(data),
  });

// DELETE /api/recipes/{id} → 204
export const deleteRecipe = (id: number) =>
  apiFetch<void>(`${RESOURCE}/${id}`, { method: "DELETE" });
