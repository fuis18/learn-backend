import { apiFetch } from "@/lib/api";
import type { CreateInventory, Inventory } from "../types/inventory.types";

const RESOURCE = "/inventory";

// GET /api/inventory
export const listInventory = () => apiFetch<Inventory[]>(RESOURCE);

// GET /api/inventory?like=soda → inventory whose name contains "soda" (server caps at 20)
export const getInventoryByLike = (name: string) =>
  apiFetch<Inventory[]>(`${RESOURCE}?like=${encodeURIComponent(name)}`);

// GET /api/inventory/{id}
export const getInventory = (id: number) =>
  apiFetch<Inventory>(`${RESOURCE}/${id}`);

// POST /api/inventory → 201
export const createInventory = (data: CreateInventory) =>
  apiFetch<Inventory>(RESOURCE, { method: "POST", body: JSON.stringify(data) });

// PATCH /api/inventory/{id} → updates only the fields sent
export const updateInventory = (id: number, data: Partial<CreateInventory>) =>
  apiFetch<Inventory>(`${RESOURCE}/${id}`, {
    method: "PATCH",
    body: JSON.stringify(data),
  });

// DELETE /api/inventory/{id} → 204
export const deleteInventory = (id: number) =>
  apiFetch<void>(`${RESOURCE}/${id}`, { method: "DELETE" });
