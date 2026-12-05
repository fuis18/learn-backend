import { z } from "zod";

/* ---------- Entities ---------- */
export interface Supplier {
  id: number;
  name: string;
  contact_email: string;
  phone: string;
  created_at: string;
}

/** GET /api/admin/suppliers/{id}: the row plus how many inventory
 * presentations currently reference it. */
export interface SupplierDetail extends Supplier {
  itemCount: number;
}

export interface SupplierInput {
  name: string;
  contact_email: string;
  phone: string;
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
