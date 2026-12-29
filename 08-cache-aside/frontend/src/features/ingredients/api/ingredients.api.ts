import { apiFetch, apiMutation } from "@/lib/api";
import type {
  CreateIngredient,
  Ingredient,
  IngredientImportItem,
  IngredientImportResult,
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

// POST /api/ingredients → 201
export const createIngredient = (data: CreateIngredient) =>
  apiMutation<Ingredient>(RESOURCE, {
    method: "POST",
    body: data,
    invalidates: INGREDIENT_IMPACT,
  });

// POST /api/ingredients with { values } → 200 with the counts of the whole
// batch. Ingredients and their presentations travel in one request; the
// backend validates the batch and writes it in a single transaction.
export const importIngredients = (values: IngredientImportItem[]) =>
  apiMutation<IngredientImportResult>(RESOURCE, {
    method: "POST",
    body: { values },
    invalidates: INGREDIENT_IMPACT,
  });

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
