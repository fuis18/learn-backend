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

// POST /api/recipes: one recipe → 201, or a batch ({ values }) → 200 with the
// counts. It is one insert operation: a single object is the create body and
// an array travels wrapped in `values`, so there is no second endpoint.
export function createRecipe(data: RecipeInput): Promise<Recipe>;
export function createRecipe(
  values: RecipeImportItem[],
): Promise<RecipeImportResult>;
export function createRecipe(
  data: RecipeInput | RecipeImportItem[],
): Promise<Recipe | RecipeImportResult> {
  return apiMutation<Recipe | RecipeImportResult>(RESOURCE, {
    method: "POST",
    body: Array.isArray(data) ? { values: data } : data,
    invalidates: [["recipes"]],
  });
}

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
