import { describe, expect, it } from "vitest";
import type { Unit } from "@/features/units";
import type { Ingredient } from "@/features/ingredients/types/ingredients.types";
import type { Recipe } from "../types/recipes.types";
import type { RecipeImportRows } from "./parseRecipesFile";
import {
  buildFullInput,
  buildRecipeImports,
  recipeKey,
  type RecipeImportContext,
} from "./importRecipes";

const gram: Unit = {
  id: 2,
  name: "Gram",
  abbreviation: "g",
  baseMultiplier: 1,
  unitType: "MASS",
  isPrimary: true,
};

const kilogram: Unit = {
  id: 3,
  name: "Kilogram",
  abbreviation: "kg",
  baseMultiplier: 1000,
  unitType: "MASS",
  isPrimary: false,
};

const unit: Unit = {
  id: 19,
  name: "Unit",
  abbreviation: "unit",
  baseMultiplier: 1,
  unitType: "UNITS",
  isPrimary: true,
};

const units = [gram, kilogram, unit];

const rice: Ingredient = {
  id: 1,
  name: "Rice",
  stock: 0,
  unitId: gram.id,
  unit: gram,
  pricePerUnit: 0.002,
  presentationCount: 1,
};

const egg: Ingredient = {
  id: 2,
  name: "Egg",
  stock: 0,
  unitId: unit.id,
  unit,
  pricePerUnit: 0.15,
  presentationCount: 1,
};

const ingredients = [rice, egg];

const baseRecipe: Recipe = {
  id: 7,
  name: "Base",
  description: "A base recipe",
  servingSize: 2,
  level: "Easy",
  tags: [],
  ingredients: [],
  steps: [
    {
      id: 1,
      stepNumber: 1,
      type: "instruction",
      instruction: "Mix",
      durationMin: 1,
    },
  ],
  totalPrice: 1,
  pricePerServing: 0.5,
  totalDurationMin: 1,
};

const rows = (overrides: Partial<RecipeImportRows> = {}): RecipeImportRows => ({
  recipes: [],
  steps: [],
  ingredients: [],
  ...overrides,
});

const ctx = (
  overrides: Partial<RecipeImportContext> = {},
): RecipeImportContext => ({
  recipes: [],
  ingredients,
  units,
  labels: {
    recipes: "recipes.csv",
    steps: "recipe_steps.csv",
    ingredients: "recipe_ingredients.csv",
  },
  ...overrides,
});

describe("buildRecipeImports", () => {
  it("builds a recipe from the three tables", () => {
    const { drafts, skipped } = buildRecipeImports(
      rows({
        recipes: [
          {
            name: "White Rice",
            description: "Fluffy rice",
            serving_size: "4",
            level: "easy",
            tags: "peruvian|side",
          },
        ],
        ingredients: [
          {
            recipe: "White Rice",
            ingredient: "Rice",
            quantity: "500",
            unit: "g",
            notes: "rinsed",
            optional: "false",
          },
        ],
        steps: [
          {
            recipe: "White Rice",
            step_number: "1",
            type: "instruction",
            instruction: "Rinse the rice",
            sub_recipe: "",
            duration_min: "3",
            notes: "",
          },
        ],
      }),
      ctx(),
    );

    expect(skipped).toBe(0);
    expect(drafts).toHaveLength(1);
    expect(drafts[0]).toMatchObject({
      name: "White Rice",
      hasSubRecipes: false,
      create: {
        name: "White Rice",
        description: "Fluffy rice",
        servingSize: 4,
        level: "Easy",
        tags: ["peruvian", "side"],
        ingredients: [
          {
            ingredientId: rice.id,
            quantity: 500,
            unitId: gram.id,
            notes: "rinsed",
            optional: false,
          },
        ],
        steps: [
          {
            type: "instruction",
            instruction: "Rinse the rice",
            durationMin: 3,
            notes: "",
          },
        ],
      },
    });
  });

  it("skips recipes that already exist and ignores their child rows", () => {
    const { drafts, skipped } = buildRecipeImports(
      rows({
        recipes: [{ name: "Base", description: "dup", serving_size: "2" }],
        steps: [
          {
            recipe: "Base",
            step_number: "1",
            type: "instruction",
            instruction: "Mix",
            duration_min: "1",
          },
        ],
      }),
      ctx({ recipes: [baseRecipe] }),
    );

    expect(skipped).toBe(1);
    expect(drafts).toHaveLength(0);
  });

  it("reports the row and table of an unknown ingredient", () => {
    expect(() =>
      buildRecipeImports(
        rows({
          recipes: [{ name: "Salad", description: "x", serving_size: "1" }],
          ingredients: [
            { recipe: "Salad", ingredient: "Quinoa", quantity: "1", unit: "g" },
          ],
        }),
        ctx(),
      ),
    ).toThrow('Row 1 (recipe_ingredients.csv): unknown ingredient "Quinoa"');
  });

  it("rejects a unit whose type does not match the ingredient", () => {
    expect(() =>
      buildRecipeImports(
        rows({
          recipes: [{ name: "Salad", description: "x", serving_size: "1" }],
          ingredients: [
            { recipe: "Salad", ingredient: "Egg", quantity: "1", unit: "g" },
          ],
        }),
        ctx(),
      ),
    ).toThrow("is not compatible with ingredient");
  });

  it("rejects an unknown subrecipe before creating anything", () => {
    expect(() =>
      buildRecipeImports(
        rows({
          recipes: [{ name: "Tart", description: "x", serving_size: "1" }],
          steps: [
            {
              recipe: "Tart",
              step_number: "1",
              type: "subrecipe",
              sub_recipe: "Nope",
              duration_min: "5",
            },
          ],
        }),
        ctx(),
      ),
    ).toThrow('Row 1 (recipe_steps.csv): unknown subrecipe "Nope"');
  });

  it("detects a subrecipe cycle before creating anything", () => {
    expect(() =>
      buildRecipeImports(
        rows({
          recipes: [
            { name: "Alpha", description: "x", serving_size: "1" },
            { name: "Beta", description: "x", serving_size: "1" },
          ],
          steps: [
            {
              recipe: "Alpha",
              step_number: "1",
              type: "subrecipe",
              sub_recipe: "Beta",
              duration_min: "1",
            },
            {
              recipe: "Beta",
              step_number: "1",
              type: "subrecipe",
              sub_recipe: "Alpha",
              duration_min: "1",
            },
          ],
        }),
        ctx(),
      ),
    ).toThrow("subrecipe cycle detected");
  });

  it("strips subrecipe steps from the create payload and resolves them later", () => {
    const { drafts } = buildRecipeImports(
      rows({
        recipes: [
          { name: "Tart", description: "x", serving_size: "1", level: "Easy" },
        ],
        steps: [
          {
            recipe: "Tart",
            step_number: "1",
            type: "instruction",
            instruction: "Preheat",
            duration_min: "10",
          },
          {
            recipe: "Tart",
            step_number: "2",
            type: "subrecipe",
            sub_recipe: "Base",
            duration_min: "5",
          },
        ],
      }),
      ctx({ recipes: [baseRecipe] }),
    );

    const draft = drafts[0];
    expect(draft.hasSubRecipes).toBe(true);
    expect(draft.create.steps).toHaveLength(1);

    const full = buildFullInput(draft, new Map([[recipeKey("Base"), 7]]));
    expect(full.steps).toEqual([
      { type: "instruction", instruction: "Preheat", durationMin: 10, notes: "" },
      { type: "subrecipe", subRecipeId: 7, durationMin: 5, notes: "" },
    ]);
  });

  it("reports validation failures with the recipe row", () => {
    expect(() =>
      buildRecipeImports(
        rows({
          recipes: [{ name: "AB", description: "x", serving_size: "1" }],
        }),
        ctx(),
      ),
    ).toThrow(
      'Row 1 (recipes.csv): name: name must be between 3 and 80 characters',
    );
  });

  it("rejects a duplicate recipe name inside the file", () => {
    expect(() =>
      buildRecipeImports(
        rows({
          recipes: [
            { name: "Rice bowl", description: "x", serving_size: "1" },
            { name: "Rice bowl", description: "y", serving_size: "2" },
          ],
        }),
        ctx(),
      ),
    ).toThrow('Row 2 (recipes.csv): duplicate recipe name "Rice bowl"');
  });
});
