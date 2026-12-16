import { apiFetch } from "@/lib/api";
import type {
  CreateIngredient,
  Ingredient,
  StockInput,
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

// PATCH /api/ingredients/{id} → updates only the fields sent
export const updateIngredient = (id: number, data: UpdateIngredient) =>
  apiFetch<Ingredient>(`${RESOURCE}/${id}`, {
    method: "PATCH",
    body: JSON.stringify(data),
  });

// DELETE /api/ingredients/{id} → 204
export const deleteIngredient = (id: number) =>
  apiFetch<void>(`${RESOURCE}/${id}`, { method: "DELETE" });

// POST /api/ingredients/{id}/stock → 200 with the ingredient after the
// addition. The quantity is measured in unitId (the ingredient's own unit
// when absent) and converted to it before being summed, so 2 kg on a
// gram-measured ingredient becomes +2000.
export const addIngredientStock = (id: number, data: StockInput) =>
  apiFetch<Ingredient>(`${RESOURCE}/${id}/stock`, {
    method: "POST",
    body: JSON.stringify(data),
  });
