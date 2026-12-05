import { z } from "zod";
import type { Unit } from "@/features/units";

/* ---------- Entity ---------- */
export interface IngredientRef {
  id: number;
  name: string;
}

export interface SupplierRef {
  id: number;
  name: string;
}

/** A presentation is what a supplier sells of an ingredient: how much of
 * it a package contains (packageQuantity, in unit) and the price of that
 * package. PricePerBaseUnit is derived on every read — the package price
 * spread over the base units it contains — so the admin compares offers on
 * equal footing. */
export interface Presentation {
  id: number;
  supplierId: number;
  supplier: SupplierRef;
  ingredientId: number;
  ingredient: IngredientRef;
  packageQuantity: number;
  unitId: number;
  unit: Unit;
  price: number;
  pricePerBaseUnit: number;
}

export interface CreatePresentation {
  supplierId: number;
  ingredientId: number;
  packageQuantity: number;
  /** 0/absent = the ingredient's own unit. */
  unitId?: number;
  price: number;
}

export interface PresentationsTableProps {
  data: Presentation[];
  isLoading?: boolean;
  isFetching?: boolean;
  error?: Error | null;
  onRetry?: () => void;
}

/* ---------- Validation ---------- */
export const presentationSchema = z.object({
  supplierId: z.coerce.number().int().positive("Select a supplier"),
  ingredientId: z.coerce
    .number()
    .int()
    .positive("Select an ingredient"),
  packageQuantity: z.coerce
    .number()
    .positive("Package quantity must be > 0"),
  unitId: z.coerce.number().int().nonnegative(),
  price: z.coerce.number().nonnegative("Invalid price"),
});

export type PresentationFormInput = z.input<typeof presentationSchema>;
export type PresentationFormValues = z.output<typeof presentationSchema>;
