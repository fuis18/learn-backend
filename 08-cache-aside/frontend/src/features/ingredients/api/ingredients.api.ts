import { apiFetch } from "@/lib/api";
import type {
  CreateIngredient,
  Ingredient,
  UpdateIngredient,
} from "../types/ingredients.types";

const RESOURCE = "/ingredients";

// GET /api/ingredients
export const listIngredients = () => apiFetch<Ingredient[]>(RESOURCE);

// GET /api/ingredients/{id}
export const getIngredient = (id: number) =>
  apiFetch<Ingredient>(`${RESOURCE}/${id}`);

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
