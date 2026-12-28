import { z } from "zod";

/* ---------- Entities ---------- */
export interface Supplier {
  id: number;
  name: string;
  contact_email: string;
  phone: string;
}

/** GET /api/admin/suppliers/{id}: the row plus how many inventory offers
 * it currently sells. */
export interface SupplierDetail extends Supplier {
  itemCount: number;
}

export interface SupplierInput {
  name: string;
  contact_email: string;
  phone: string;
}

/* ---------- Bulk import (POST /api/admin/suppliers with { values }) ---------- */

/** One purchase offer nested in a supplier import row. */
export interface SupplierImportOffer {
  ingredientId: number;
  packageQuantity: number;
  unitId: number;
  price: number;
}

/**
 * One import row: a new supplier (name, contact_email, phone) or an existing
 * target (id) whose `offers` are added.
 */
export interface SupplierImportItem {
  id?: number;
  name?: string;
  contact_email?: string;
  phone?: string;
  offers?: SupplierImportOffer[];
}

export interface SupplierImportResult {
  imported: number;
  skipped: number;
}

/* ---------- Validation ---------- */
export const supplierSchema = z.object({
  name: z
    .string()
    .trim()
    .min(1, "Name is required")
    .max(120, "Name must be at most 120 characters"),
  contact_email: z
    .email("Contact email must be a valid address")
    .max(254, "Contact email must be at most 254 characters"),
  phone: z
    .string()
    .trim()
    .max(40, "Phone must be at most 40 characters")
    .optional()
    .default(""),
});

export type SupplierFormValues = z.infer<typeof supplierSchema>;
export type SupplierFormInput = z.input<typeof supplierSchema>;
