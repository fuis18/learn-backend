import { z } from "zod";

export interface ProductsTableProps {
  data: Product[];
  isLoading?: boolean;
  error?: Error | null;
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
