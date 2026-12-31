import { apiFetch, apiMutation } from "@/lib/api";
import type {
  CreateIngredient,
  Ingredient,
  IngredientImportItem,
  IngredientImportResult,
  StockInput,
  UpdateIngredient,
} from "../types/ingredients.types";

const RESOURCE = "/ingredients";

// An ingredient write feeds the ingredient list, the purchase offers, the
// recipe totals and the cached product price.
const INGREDIENT_IMPACT = [
  ["ingredients"],
  ["inventory"],
  ["recipes"],
  ["products"],
] as const;

// GET /api/ingredients
export const listIngredients = () => apiFetch<Ingredient[]>(RESOURCE);

// GET /api/ingredients/{id}
export const getIngredient = (id: number) =>
  apiFetch<Ingredient>(`${RESOURCE}/${id}`);

// Lookups run in SQL on the backend (?name=, ?like=): only the matching
// ingredients travel over the wire instead of the whole list. They mirror
// the products slice lookups (getProductByName / getProductByLike).
// They resolve to undefined/[] when there is no match.

// GET /api/ingredients?name=Harina → exact match (case-insensitive), undefined when no match
export const getIngredientByName = async (name: string) => {
  const ingredients = await apiFetch<Ingredient[]>(
    `${RESOURCE}?name=${encodeURIComponent(name)}`,
  );
  return ingredients[0];
};

// GET /api/ingredients?like=har → ingredients whose name contains "har" (server caps at 20)
export const getIngredientByLike = (name: string) =>
  apiFetch<Ingredient[]>(`${RESOURCE}?like=${encodeURIComponent(name)}`);

// POST /api/ingredients: one item → 201, or a batch ({ values }) → 200 with
// the counts. It is one insert operation: a single object is the create body
// and an array travels wrapped in `values` so the backend can tell them
// apart without a second endpoint.
export function createIngredient(data: CreateIngredient): Promise<Ingredient>;
export function createIngredient(
  values: IngredientImportItem[],
): Promise<IngredientImportResult>;
export function createIngredient(
  data: CreateIngredient | IngredientImportItem[],
): Promise<Ingredient | IngredientImportResult> {
  return apiMutation<Ingredient | IngredientImportResult>(RESOURCE, {
    method: "POST",
    body: Array.isArray(data) ? { values: data } : data,
    invalidates: INGREDIENT_IMPACT,
  });
}

// PATCH /api/ingredients/{id} → updates only the fields sent
export const updateIngredient = (id: number, data: UpdateIngredient) =>
  apiMutation<Ingredient>(`${RESOURCE}/${id}`, {
    method: "PATCH",
    body: data,
    invalidates: INGREDIENT_IMPACT,
  });

// DELETE /api/ingredients/{id} → 204
export const deleteIngredient = (id: number) =>
  apiMutation<void>(`${RESOURCE}/${id}`, {
    method: "DELETE",
    invalidates: [["ingredients"], ["inventory"], ["recipes"]],
  });

// POST /api/ingredients/{id}/stock → 200 with the ingredient after the
// addition. The quantity is measured in unitId (the ingredient's own unit
// when absent) and converted to it before being summed, so 2 kg on a
// gram-measured ingredient becomes +2000.
export const addIngredientStock = (id: number, data: StockInput) =>
  apiMutation<Ingredient>(`${RESOURCE}/${id}/stock`, {
    method: "POST",
    body: data,
    invalidates: [["ingredients"]],
  });
