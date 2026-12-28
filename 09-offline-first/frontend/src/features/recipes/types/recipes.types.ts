import { z } from "zod";

/* ---------- Entity ---------- */
export type DifficultyLevel = "Easy" | "Medium" | "Hard";

export interface Ingredient {
  id: number;
  name: string;
  ingredientId: number;
  quantity: number;
  unitId: number;
  unit: string;
  unitType: string;
  notes?: string;
  optional: boolean;
  lineTotal: number;
}

export type Step =
  | {
      id: number;
      stepNumber: number;
      type: "instruction";
      instruction: string;
      durationMin: number;
      notes?: string;
    }
  | {
      id: number;
      stepNumber: number;
      type: "subrecipe";
      /** Id of another recipe used as a component of this one. */
      subRecipeId: number;
      subRecipeName?: string;
      durationMin?: number;
      notes?: string;
    };

export interface Recipe {
  id: number;
  name: string;
  description: string;
  servingSize: number;
  level: DifficultyLevel;
  tags: string[];
  ingredients: Ingredient[];
  steps: Step[];
  totalPrice: number;
  pricePerServing: number;
  /** Derived by the API: the sum of the durationMin of every step. */
  totalDurationMin: number;
}

export interface IngredientInput {
  ingredientId: number;
  quantity: number;
  unitId: number;
  notes?: string;
  optional: boolean;
}

export type StepInput =
  | {
      type: "instruction";
      instruction: string;
      durationMin: number;
      notes?: string;
    }
  | {
      type: "subrecipe";
      subRecipeId: number;
      durationMin?: number;
      notes?: string;
    };

export interface RecipeInput {
  name: string;
  description: string;
  servingSize: number;
  level: DifficultyLevel;
  tags: string[];
  ingredients: IngredientInput[];
  steps: StepInput[];
}

/* ---------- Bulk import (POST /api/recipes with { values }) ---------- */

/** A subrecipe step of the import body points at its target by name. */
export type RecipeImportStep =
  | {
      type: "instruction";
      instruction: string;
      durationMin: number;
      notes?: string;
    }
  | {
      type: "subrecipe";
      subRecipeName: string;
      durationMin?: number;
      notes?: string;
    };

export interface RecipeImportItem {
  name: string;
  description: string;
  servingSize: number;
  level: DifficultyLevel;
  tags: string[];
  ingredients: IngredientInput[];
  steps: RecipeImportStep[];
}

export interface RecipeImportResult {
  imported: number;
  skipped: number;
}

/* ---------- Components ---------- */
export interface RecipesTableProps {
  data: Recipe[];
  selectedId: number | null;
  onSelect: (id: number) => void;
  onDelete: (id: number) => void;
  isLoading?: boolean;
  error?: Error | null;
  onRetry?: () => void;
}

export interface RecipesFormProps {
  recipe?: Recipe;
  recipes: Recipe[];
  onSubmit: (data: RecipeInput) => void | Promise<void>;
  onCancel: () => void;
}

/* ---------- Form ---------- */
export interface IngredientFormValue {
  id: number;
  ingredientId: number;
  quantity: number;
  unitId: number;
  notes: string;
  optional: boolean;
}

export interface StepFormValue {
  id: number;
  type: "instruction" | "subrecipe";
  instruction: string;
  subRecipeId: number;
  durationMin: number;
  notes: string;
}

export interface RecipeFormValues {
  name: string;
  description: string;
  servingSize: number;
  level: DifficultyLevel;
  tags: string[];
  ingredients: IngredientFormValue[];
  steps: StepFormValue[];
}

/* ---------- Validation ---------- */
const ingredientSchema = z.object({
  id: z.number(),
  ingredientId: z.number().int().positive("Select an ingredient"),
  quantity: z.number().positive("Quantity must be greater than 0"),
  unitId: z.number().int().positive("Unit is required"),
  notes: z.string(),
  optional: z.boolean(),
});

const stepSchema = z
  .object({
    id: z.number(),
    type: z.enum(["instruction", "subrecipe"]),
    instruction: z.string(),
    subRecipeId: z.number(),
    durationMin: z.number().nonnegative("Duration cannot be negative"),
    notes: z.string(),
  })
  .superRefine((step, ctx) => {
    if (step.type === "instruction" && !step.instruction.trim()) {
      ctx.addIssue({
        code: "custom",
        path: ["instruction"],
        message: "Instruction is required",
      });
    }

    if (step.type === "subrecipe" && step.subRecipeId <= 0) {
      ctx.addIssue({
        code: "custom",
        path: ["subRecipeId"],
        message: "Select a subrecipe",
      });
    }
  });

export const recipeSchema = z.object({
  name: z.string().trim().min(3, "Invalid name").max(80, "Maximum 80 characters"),
  description: z.string().trim().min(1, "Description is required"),
  servingSize: z.number().int().positive("Servings must be greater than 0"),
  level: z.enum(["Easy", "Medium", "Hard"]),
  tags: z.array(z.string().trim().min(1)),
  ingredients: z.array(ingredientSchema),
  steps: z.array(stepSchema),
});
