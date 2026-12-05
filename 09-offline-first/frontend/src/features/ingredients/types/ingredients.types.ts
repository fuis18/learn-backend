import { z } from "zod";
import type { Unit } from "@/features/units";

/* ---------- Entity ---------- */
/** The ingredient carries no price of its own: unitCost is derived from
 * the supplier presentations (what one unit costs through the best offer)
 * and is only used by the products combobox; the ingredients page itself
 * lists name and unit. */
export interface Ingredient {
  id: number;
  name: string;
  unitId: number;
  unit: Unit;
  unitCost: number;
}

export interface CreateIngredient {
  name: string;
  unitId: number;
}

export type UpdateIngredient = Partial<CreateIngredient>;

export interface IngredientsTableProps {
  data: Ingredient[];
  isLoading?: boolean;
  isFetching?: boolean;
  error?: Error | null;
  onRetry?: () => void;
}

/* ---------- Validation ---------- */
export const ingredientSchema = z.object({
  name: z.string().trim().min(1, "Name is required").max(80, "Maximum 80 characters"),
  unitId: z.coerce.number().int("Invalid unit").positive("Select a unit"),
});

export type IngredientFormInput = z.input<typeof ingredientSchema>;
export type IngredientFormValues = z.output<typeof ingredientSchema>;
