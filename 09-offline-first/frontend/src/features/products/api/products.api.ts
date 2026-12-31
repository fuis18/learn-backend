import { apiFetch, apiMutation } from "@/lib/api";
import type {
  CreateProduct,
  ImportResult,
  Product,
  UpdateProduct,
} from "../types/products.types";

const RESOURCE = "/products";

// GET /api/products
export const listProducts = () => apiFetch<Product[]>(RESOURCE);

// GET /api/products/{id}
export const getProduct = (id: number) =>
  apiFetch<Product>(`${RESOURCE}/${id}`);

// POST /api/products: one product → 201, or a batch ({ values }) → 200 with
// the counts. It is one insert operation: a single object is the create body
// and an array travels wrapped in `values`; the backend validates the batch,
// upserts by code (else name) and writes everything in a single transaction
// (all or nothing). Stock is never sent: it is computed by the server.
export function createProduct(data: CreateProduct): Promise<Product>;
export function createProduct(
  values: CreateProduct[],
): Promise<ImportResult>;
export function createProduct(
  data: CreateProduct | CreateProduct[],
): Promise<Product | ImportResult> {
  return apiMutation<Product | ImportResult>(RESOURCE, {
    method: "POST",
    body: Array.isArray(data) ? { values: data } : data,
    invalidates: [["products"]],
  });
}

// PATCH /api/products/{id} → replaces name and items (code is immutable)
export const updateProduct = (id: number, data: UpdateProduct) =>
  apiMutation<Product>(`${RESOURCE}/${id}`, {
    method: "PATCH",
    body: data,
    invalidates: [["products"]],
  });

// Lookups run in SQL on the backend (?code=, ?name=, ?like=): only the
// matching products travel over the wire instead of the whole list.
// They resolve to undefined/[] when there is no match.

// GET /api/products?code=123 → exact match, undefined when no match
export const getProductByCode = async (code: string) => {
  const products = await apiFetch<Product[]>(
    `${RESOURCE}?code=${encodeURIComponent(code)}`,
  );
  return products[0];
};

// GET /api/products?name=Coca → exact match (case-insensitive), undefined when no match
export const getProductByName = async (name: string) => {
  const products = await apiFetch<Product[]>(
    `${RESOURCE}?name=${encodeURIComponent(name)}`,
  );
  return products[0];
};

// GET /api/products?like=co → products whose name contains "co" (server caps at 20)
export const getProductByLike = (name: string) =>
  apiFetch<Product[]>(`${RESOURCE}?like=${encodeURIComponent(name)}`);

// DELETE /api/products/{id} → 204
export const deleteProduct = (id: number) =>
  apiMutation<void>(`${RESOURCE}/${id}`, {
    method: "DELETE",
    invalidates: [["products"]],
  });
