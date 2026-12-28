import { z } from "zod";

export interface ProductsTableProps {
  data: Product[];
  isLoading?: boolean;
  isFetching?: boolean;
  error?: Error | null;
  onRetry?: () => void;
}

/* ---------- Entity ---------- */
export interface Product {
  id: number;
  code: string;
  name: string;
  price: number;
  stock: number;
}

export interface CreateProduct {
  code?: string;
  name: string;
  price: number;
  stock: number;
}

/* ---------- Bulk import (POST /api/products with { values }) ---------- */

/** One parsed file row sent to the import endpoint. */
export interface ImportItem {
  code: string;
  name: string;
  price: number;
  /** null → keep the stock of an existing product, 0 for a new one. */
  stock: number | null;
}

/** Counts returned by the import endpoint (all or nothing). */
export interface ImportResult {
  imported: number;
  updated: number;
  skipped: number;
}

/* ---------- Validation ---------- */
const optionalCode = z.preprocess(
  (value) => (value === "" || value === null ? undefined : value),
  z.string().trim().regex(/^\d+$/, "Invalid code").optional(),
);

export const productSchema = z.object({
  code: optionalCode,
  name: z.string().min(3, "Invalid name").max(30, "Maximum 30 characters"),
  price: z.coerce.number().positive("Invalid price"),
  stock: z.coerce.number().int("Invalid stock").nonnegative("Invalid stock"),
});

export type ProductFormInput = z.input<typeof productSchema>;
export type ProductFormValues = z.output<typeof productSchema>;
