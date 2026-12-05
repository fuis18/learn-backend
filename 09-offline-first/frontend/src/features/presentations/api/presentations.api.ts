import { apiFetch } from "@/lib/api";
import type {
  CreatePresentation,
  Presentation,
} from "../types/presentations.types";

const RESOURCE = "/admin/presentations";

// GET /api/admin/presentations → 200 with every presentation (supplier +
// ingredient + package + price)
export const listPresentations = () =>
  apiFetch<Presentation[]>(RESOURCE);

// GET /api/admin/presentations?ingredientId= → the presentations of one ingredient
export const getPresentationsByIngredient = (ingredientId: number) =>
  apiFetch<Presentation[]>(
    `${RESOURCE}?ingredientId=${ingredientId}`,
  );

// GET /api/admin/presentations?like=flour → presentations whose ingredient or
// supplier name contains "flour" (server caps at 20)
export const getPresentationsByLike = (name: string) =>
  apiFetch<Presentation[]>(`${RESOURCE}?like=${encodeURIComponent(name)}`);

// GET /api/admin/presentations/{id}
export const getPresentation = (id: number) =>
  apiFetch<Presentation>(`${RESOURCE}/${id}`);

// POST /api/admin/presentations → 201
export const createPresentation = (data: CreatePresentation) =>
  apiFetch<Presentation>(RESOURCE, {
    method: "POST",
    body: JSON.stringify(data),
  });

// PATCH /api/admin/presentations/{id} → updates only the fields sent
export const updatePresentation = (
  id: number,
  data: Partial<CreatePresentation>,
) =>
  apiFetch<Presentation>(`${RESOURCE}/${id}`, {
    method: "PATCH",
    body: JSON.stringify(data),
  });

// DELETE /api/admin/presentations/{id} → 204
export const deletePresentation = (id: number) =>
  apiFetch<void>(`${RESOURCE}/${id}`, { method: "DELETE" });
