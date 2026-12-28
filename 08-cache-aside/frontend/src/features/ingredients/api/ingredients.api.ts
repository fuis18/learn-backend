import { apiFetch } from "@/lib/api";
import type {
  CreateIngredient,
  Ingredient,
  IngredientImportItem,
  IngredientImportResult,
  UpdateIngredient,
} from "../types/ingredients.types";

const RESOURCE = "/ingredients";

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
  apiFetch<Ingredient>(RESOURCE, {
    method: "POST",
    body: JSON.stringify(data),
  });

// POST /api/ingredients with { values } → 200 with the counts of the whole
// batch. Ingredients and their presentations travel in one request; the
// backend validates the batch and writes it in a single transaction.
export const importIngredients = (values: IngredientImportItem[]) =>
  apiFetch<IngredientImportResult>(RESOURCE, {
    method: "POST",
    body: JSON.stringify({ values }),
  });

// PATCH /api/ingredients/{id} → updates only the fields sent
export const updateIngredient = (id: number, data: UpdateIngredient) =>
  apiFetch<Ingredient>(`${RESOURCE}/${id}`, {
    method: "PATCH",
    body: JSON.stringify(data),
  });

// DELETE /api/ingredients/{id} → 204
export const deleteIngredient = (id: number) =>
  apiFetch<void>(`${RESOURCE}/${id}`, { method: "DELETE" });
