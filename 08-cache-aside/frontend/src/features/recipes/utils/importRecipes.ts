import { z } from "zod";
import type { Unit } from "@/features/units";
import type { Ingredient } from "@/features/ingredients/types/ingredients.types";
import type {
  DifficultyLevel,
  Recipe,
  RecipeInput,
  StepInput,
} from "../types/recipes.types";
import {
  formatImportError,
  isBlankRow,
  pick,
  rowError,
} from "@/lib/importFile";
import type { RecipeImportRows } from "./parseRecipesFile";

export interface RecipeImportLabels {
  /** Where a row number points, e.g. "recipes.csv" or "Recipes sheet". */
  recipes: string;
  steps: string;
  ingredients: string;
}

export interface RecipeImportContext {
  /** Existing recipes: duplicate detection and subrecipe resolution. */
  recipes: Recipe[];
  ingredients: Ingredient[];
  units: Unit[];
  labels: RecipeImportLabels;
}

export interface RecipeDraft {
  name: string;
  /**
   * Payload to POST first. Subrecipe steps are stripped: their targets may
   * not exist yet, and the backend rejects a subRecipeId of 0.
   */
  create: RecipeInput;
  /** Every step of the recipe; subrecipe targets are referenced by name. */
  fullSteps: ResolvableStep[];
  hasSubRecipes: boolean;
}

export interface ResolvableStep {
  step: StepInput;
  /** Target recipe name as written in the file, for subrecipe steps. */
  subRecipeName?: string;
}

export interface RecipeImportResult {
  drafts: RecipeDraft[];
  skipped: number;
}

export const recipeKey = (name: string) => name.trim().toLowerCase();

const LEVELS: Record<string, DifficultyLevel> = {
  easy: "Easy",
  medium: "Medium",
  hard: "Hard",
};

const toNumber = (value: string, fallback?: number): number => {
  if (value.trim() === "" && fallback !== undefined) return fallback;
  const parsed = Number(value);
  return Number.isFinite(parsed) ? parsed : Number.NaN;
};

const parseTags = (value: string): string[] =>
  value
    .split(/[|;,]/)
    .map((tag) => tag.trim())
    .filter(Boolean);

const parseBool = (value: string): boolean =>
  /^(true|1|yes|y|si|sí)$/i.test(value.trim());

/** Structure of a recipe as it arrives in the file, before validation. */
interface RawRecipe {
  sourceLabel: string;
  name: string;
  description: string;
  servingSize: number;
  level: string;
  tags: string[];
  ingredients: RawIngredientLine[];
  steps: RawStep[];
}

interface RawIngredientLine {
  sourceLabel: string;
  ingredientId: number;
  quantity: number;
  unitId: number;
  notes: string;
  optional: boolean;
}

interface RawStep {
  sourceLabel: string;
  stepNumber: number;
  type: "instruction" | "subrecipe";
  instruction: string;
  subRecipeName: string;
  durationMin: number;
  notes: string;
}

const rawRecipeSchema = z.object({
  name: z
    .string()
    .trim()
    .min(3, "name must be between 3 and 80 characters")
    .max(80, "name must be between 3 and 80 characters"),
  description: z.string().trim().min(1, "description is required"),
  servingSize: z.number().int().positive("servingSize must be > 0"),
  level: z.enum(["Easy", "Medium", "Hard"]),
  tags: z.array(z.string().trim().min(1)),
  ingredients: z.array(
    z.object({
      ingredientId: z
        .number()
        .int()
        .positive("ingredientId must be a positive integer"),
      quantity: z.number().positive("quantity must be > 0"),
      unitId: z.number().int().positive("unitId must be a positive integer"),
      notes: z.string(),
      optional: z.boolean(),
    }),
  ),
  steps: z
    .array(
      z.object({
        stepNumber: z.number(),
        type: z.enum(["instruction", "subrecipe"]),
        instruction: z.string(),
        subRecipeName: z.string(),
        durationMin: z.number().nonnegative("durationMin must be >= 0"),
        notes: z.string(),
      }),
    )
    .superRefine((steps, ctx) => {
      steps.forEach((step, index) => {
        if (step.type === "instruction" && !step.instruction.trim()) {
          ctx.addIssue({
            code: "custom",
            path: [index, "instruction"],
            message: "instruction is required",
          });
        }
        if (step.type === "subrecipe" && !step.subRecipeName.trim()) {
          ctx.addIssue({
            code: "custom",
            path: [index, "subRecipeName"],
            message: "subrecipe is required",
          });
        }
      });
    }),
});

/**
 * Turns the three export tables into validated recipes ready to POST.
 *
 * Nothing is created until every row resolves and validates: unknown
 * ingredients, incompatible units, missing subrecipes and cycles are all
 * reported with the row and table they came from, so a bad file can never
 * leave a half-imported catalog behind.
 */
export function buildRecipeImports(
  rows: RecipeImportRows,
  ctx: RecipeImportContext,
): RecipeImportResult {
  const { labels } = ctx;

  const existingByName = new Map(
    ctx.recipes.map((recipe) => [recipeKey(recipe.name), recipe]),
  );
  const existingById = new Map(ctx.recipes.map((recipe) => [recipe.id, recipe]));
  const ingredientsById = new Map(ctx.ingredients.map((item) => [item.id, item]));
  const ingredientsByName = new Map(
    ctx.ingredients.map((item) => [recipeKey(item.name), item]),
  );
  const unitsById = new Map(ctx.units.map((unit) => [unit.id, unit]));
  const unitsByName = new Map(
    ctx.units.flatMap(
      (unit) =>
        [
          [recipeKey(unit.abbreviation), unit],
          [recipeKey(unit.name), unit],
        ] as const,
    ),
  );
  const unitsByType = new Map<string, Unit>(
    ctx.units
      .filter((unit) => unit.isPrimary)
      .map((unit) => [unit.unitType, unit] as [string, Unit]),
  );

  const drafts = new Map<string, RawRecipe>();
  const duplicates = new Set<string>();

  rows.recipes.forEach((row, index) => {
    if (isBlankRow(row)) return;
    const label = `Row ${index + 1} (${labels.recipes})`;

    const name = pick(row, "name");
    if (!name) throw rowError(label, "name is required");

    const key = recipeKey(name);
    if (drafts.has(key)) {
      throw rowError(label, `duplicate recipe name "${name}"`);
    }
    if (existingByName.has(key)) {
      duplicates.add(key);
      return;
    }

    const levelValue = pick(row, "level");
    drafts.set(key, {
      sourceLabel: label,
      name,
      description: pick(row, "description"),
      servingSize: toNumber(pick(row, "serving_size", "servingSize", "servings")),
      level: LEVELS[levelValue.trim().toLowerCase()] ?? levelValue,
      tags: parseTags(pick(row, "tags")),
      ingredients: [],
      steps: [],
    });
  });

  // Rows that belong to an already existing recipe are ignored, not errors.
  const belongsToExisting = (key: string) =>
    duplicates.has(key) || existingByName.has(key);

  rows.ingredients.forEach((row, index) => {
    if (isBlankRow(row)) return;
    const label = `Row ${index + 1} (${labels.ingredients})`;

    const recipeName = pick(row, "recipe", "recipe_name", "recipeName");
    if (!recipeName) throw rowError(label, "recipe is required");
    const key = recipeKey(recipeName);
    const draft = drafts.get(key);
    if (!draft) {
      if (belongsToExisting(key)) return;
      throw rowError(label, `unknown recipe "${recipeName}"`);
    }

    const ingredientValue = pick(
      row,
      "ingredient",
      "ingredient_name",
      "ingredientName",
      "ingredientId",
    );
    if (!ingredientValue) throw rowError(label, "ingredient is required");
    const ingredient = /^\d+$/.test(ingredientValue)
      ? ingredientsById.get(Number(ingredientValue))
      : ingredientsByName.get(recipeKey(ingredientValue));
    if (!ingredient) {
      throw rowError(label, `unknown ingredient "${ingredientValue}"`);
    }

    const unitValue = pick(
      row,
      "unit",
      "unitId",
      "unit_name",
      "unitName",
      "unit_abbreviation",
    );
    const typeValue = pick(row, "unit_type", "unitType", "type");
    const unit = /^\d+$/.test(unitValue)
      ? unitsById.get(Number(unitValue))
      : (unitsByName.get(recipeKey(unitValue)) ??
        (typeValue ? unitsByType.get(typeValue) : undefined));
    if (!unit) {
      throw rowError(
        label,
        `unknown unit "${unitValue || typeValue}" for ${ingredient.name}`,
      );
    }
    // The backend rejects a unit whose type differs from the ingredient's.
    if (unit.unitType !== ingredient.unit.unitType) {
      throw rowError(
        label,
        `unit "${unit.abbreviation}" (${unit.unitType}) is not compatible with ingredient "${ingredient.name}" (${ingredient.unit.unitType})`,
      );
    }

    draft.ingredients.push({
      sourceLabel: label,
      ingredientId: ingredient.id,
      quantity: toNumber(pick(row, "quantity", "qty")),
      unitId: unit.id,
      notes: pick(row, "notes", "note"),
      optional: parseBool(pick(row, "optional")),
    });
  });

  rows.steps.forEach((row, index) => {
    if (isBlankRow(row)) return;
    const label = `Row ${index + 1} (${labels.steps})`;

    const recipeName = pick(row, "recipe", "recipe_name", "recipeName");
    if (!recipeName) throw rowError(label, "recipe is required");
    const key = recipeKey(recipeName);
    const draft = drafts.get(key);
    if (!draft) {
      if (belongsToExisting(key)) return;
      throw rowError(label, `unknown recipe "${recipeName}"`);
    }

    const subRecipeValue = pick(
      row,
      "sub_recipe",
      "subRecipe",
      "subrecipe",
      "sub_recipe_name",
    );
    const typeValue = pick(row, "type").trim().toLowerCase();

    let type: "instruction" | "subrecipe";
    if (typeValue === "instruction" || typeValue === "subrecipe") {
      type = typeValue;
    } else if (typeValue === "") {
      type = subRecipeValue ? "subrecipe" : "instruction";
    } else {
      throw rowError(
        label,
        `unknown step type "${typeValue}" (expected instruction or subrecipe)`,
      );
    }

    const instruction = pick(row, "instruction", "text");
    if (type === "instruction" && !instruction) {
      throw rowError(label, "instruction is required");
    }
    if (type === "subrecipe" && !subRecipeValue) {
      throw rowError(label, "subrecipe is required");
    }

    const stepNumber = toNumber(
      pick(row, "step_number", "stepNumber", "position", "step"),
      draft.steps.length + 1,
    );
    const durationMin = toNumber(
      pick(row, "duration_min", "durationMin", "duration"),
      0,
    );

    draft.steps.push({
      sourceLabel: label,
      stepNumber: Number.isFinite(stepNumber)
        ? stepNumber
        : draft.steps.length + 1,
      type,
      instruction,
      subRecipeName: type === "subrecipe" ? subRecipeValue.trim() : "",
      durationMin: Number.isFinite(durationMin) ? durationMin : 0,
      notes: pick(row, "notes"),
    });
  });

  // Every subrecipe target must exist among the imported or existing recipes.
  const knownRecipes = new Set([...existingByName.keys(), ...drafts.keys()]);
  for (const draft of drafts.values()) {
    draft.steps.sort((a, b) => a.stepNumber - b.stepNumber);
    for (const step of draft.steps) {
      if (step.type === "subrecipe" && !knownRecipes.has(recipeKey(step.subRecipeName))) {
        throw rowError(
          step.sourceLabel,
          `unknown subrecipe "${step.subRecipeName}"`,
        );
      }
    }
  }

  assertNoSubRecipeCycle(drafts, existingByName, existingById);

  const pending: RecipeDraft[] = [];
  let skipped = duplicates.size;

  for (const draft of drafts.values()) {
    const parsed = rawRecipeSchema.safeParse({
      name: draft.name,
      description: draft.description,
      servingSize: draft.servingSize,
      level: draft.level,
      tags: draft.tags,
      ingredients: draft.ingredients,
      steps: draft.steps,
    });
    if (!parsed.success) {
      throw rowError(
        draft.sourceLabel,
        formatImportError(parsed.error, "invalid recipe"),
      );
    }

    const ingredients = parsed.data.ingredients.map(
      ({ ingredientId, quantity, unitId, notes, optional }) => ({
        ingredientId,
        quantity,
        unitId,
        notes,
        optional,
      }),
    );

    const fullSteps: ResolvableStep[] = parsed.data.steps.map((step) => {
      if (step.type === "subrecipe") {
        return {
          step: {
            type: "subrecipe" as const,
            subRecipeId: 0,
            durationMin: step.durationMin,
            notes: step.notes,
          },
          subRecipeName: step.subRecipeName,
        };
      }
      return {
        step: {
          type: "instruction" as const,
          instruction: step.instruction,
          durationMin: step.durationMin,
          notes: step.notes,
        },
      };
    });

    const base = {
      name: parsed.data.name,
      description: parsed.data.description,
      servingSize: parsed.data.servingSize,
      level: parsed.data.level,
      tags: parsed.data.tags,
      ingredients,
    };

    pending.push({
      name: base.name,
      create: {
        ...base,
        steps: fullSteps
          .filter((entry) => entry.step.type === "instruction")
          .map((entry) => entry.step),
      },
      fullSteps,
      hasSubRecipes: fullSteps.some(
        (entry) => entry.step.type === "subrecipe",
      ),
    });
  }

  return { drafts: pending, skipped };
}

/**
 * Builds the payload that replaces a recipe once every id is known, filling
 * each subrecipe step with the id of its target recipe.
 */
export function buildFullInput(
  draft: RecipeDraft,
  idByName: Map<string, number>,
): RecipeInput {
  return {
    name: draft.create.name,
    description: draft.create.description,
    servingSize: draft.create.servingSize,
    level: draft.create.level,
    tags: draft.create.tags,
    ingredients: draft.create.ingredients,
    steps: draft.fullSteps.map(({ step, subRecipeName }) => {
      if (step.type !== "subrecipe" || !subRecipeName) return step;
      const id = idByName.get(recipeKey(subRecipeName));
      if (id === undefined) {
        throw new Error(`subrecipe "${subRecipeName}" was not imported`);
      }
      return { ...step, subRecipeId: id };
    }),
  };
}

/**
 * Rejects a file whose subrecipe references would create a cycle (A → B → A).
 * The backend would only discover it when the second recipe of the cycle is
 * updated, i.e. after the first ones were already created.
 */
function assertNoSubRecipeCycle(
  drafts: Map<string, RawRecipe>,
  existingByName: Map<string, Recipe>,
  existingById: Map<number, Recipe>,
): void {
  const edges = new Map<string, string[]>();
  const addEdge = (from: string, to: string) => {
    if (!from || !to) return;
    if (from === to) {
      throw new Error(`subrecipe cycle detected: ${from} → ${from}`);
    }
    edges.set(from, [...(edges.get(from) ?? []), to]);
  };

  for (const recipe of existingByName.values()) {
    const from = recipeKey(recipe.name);
    for (const step of recipe.steps) {
      if (step.type !== "subrecipe") continue;
      const target = step.subRecipeName
        ? recipeKey(step.subRecipeName)
        : recipeKey(existingById.get(step.subRecipeId)?.name ?? "");
      addEdge(from, target);
    }
  }

  for (const draft of drafts.values()) {
    const from = recipeKey(draft.name);
    for (const step of draft.steps) {
      if (step.type === "subrecipe") addEdge(from, recipeKey(step.subRecipeName));
    }
  }

  const visiting = new Set<string>();
  const visited = new Set<string>();
  const stack: string[] = [];

  const visit = (node: string) => {
    if (visited.has(node)) return;
    if (visiting.has(node)) {
      const cycle = [...stack.slice(stack.indexOf(node)), node].join(" → ");
      throw new Error(`subrecipe cycle detected: ${cycle}`);
    }
    visiting.add(node);
    stack.push(node);
    for (const next of edges.get(node) ?? []) visit(next);
    stack.pop();
    visiting.delete(node);
    visited.add(node);
  };

  for (const node of edges.keys()) visit(node);
}
