import { readFileSync } from "node:fs";
import path from "node:path";
import { describe, expect, it } from "vitest";
import { parseRecipesCsvFiles } from "./parseRecipesFile";
import { buildRecipeImports } from "./importRecipes";
import type { Unit } from "@/features/units";
import type { Ingredient } from "@/features/ingredients/types/ingredients.types";

// The seed CSVs committed at the root of the stage are the files a user
// exports and imports, so they are the most realistic fixture available.
const SEED_DIR = path.resolve(import.meta.dirname, "../../../../../");

const seedFile = (name: string) =>
  new File([readFileSync(path.join(SEED_DIR, name), "utf8")], name, {
    type: "text/csv",
  });

const UNITS: Unit[] = [
  { id: 1, name: "Gramo", abbreviation: "g", baseMultiplier: 1, unitType: "MASA", isPrimary: true },
  { id: 2, name: "Kilogramo", abbreviation: "kg", baseMultiplier: 1000, unitType: "MASA", isPrimary: false },
  { id: 3, name: "Mililitro", abbreviation: "ml", baseMultiplier: 1, unitType: "VOLUMEN", isPrimary: true },
  { id: 4, name: "Cucharada", abbreviation: "tbsp", baseMultiplier: 14.786765, unitType: "VOLUMEN", isPrimary: false },
  { id: 5, name: "Unidad", abbreviation: "u", baseMultiplier: 1, unitType: "UNIDADES", isPrimary: true },
];

const PRIMARY_BY_TYPE = new Map<string, Unit>(
  UNITS.filter((unit) => unit.isPrimary).map(
    (unit) => [unit.unitType, unit] as [string, Unit],
  ),
);

async function seedIngredients(): Promise<Ingredient[]> {
  const { default: Papa } = await import("papaparse");
  const rows = Papa.parse<{ id: string; name: string; unit_type: string }>(
    readFileSync(path.join(SEED_DIR, "ingredients.csv"), "utf8"),
    { header: true, skipEmptyLines: true },
  ).data;

  return rows
    .filter((row) => row.name)
    .map((row) => {
      const primary = PRIMARY_BY_TYPE.get(row.unit_type.trim());
      if (!primary) {
        throw new Error(`No primary unit for type ${row.unit_type}`);
      }
      return {
        id: Number(row.id),
        name: row.name.trim(),
        unitId: primary.id,
        unit: primary,
        pricePerUnit: 0,
        presentationCount: 0,
      };
    });
}

describe("recipe import against the committed seed files", () => {
  it("parses and validates recipes.csv, recipe_steps.csv and recipe_ingredients.csv", async () => {
    const rows = await parseRecipesCsvFiles({
      recipes: seedFile("recipes.csv"),
      steps: seedFile("recipe_steps.csv"),
      ingredients: seedFile("recipe_ingredients.csv"),
    });

    expect(rows.recipes.length).toBeGreaterThan(0);
    expect(rows.steps.length).toBeGreaterThan(0);
    expect(rows.ingredients.length).toBeGreaterThan(0);

    const { drafts, skipped } = buildRecipeImports(rows, {
      recipes: [],
      ingredients: await seedIngredients(),
      units: UNITS,
      labels: {
        recipes: "recipes.csv",
        steps: "recipe_steps.csv",
        ingredients: "recipe_ingredients.csv",
      },
    });

    expect(skipped).toBe(0);
    expect(drafts).toHaveLength(rows.recipes.length);

    // Every recipe kept its steps and ingredients, and the ones referenced as
    // a subrecipe were recognised (they are in the same file).
    const withSubRecipe = drafts.filter((draft) => draft.hasSubRecipes);
    expect(withSubRecipe.length).toBeGreaterThan(0);
    for (const draft of drafts) {
      expect(draft.create.name.length).toBeGreaterThanOrEqual(3);
      expect(draft.create.ingredients.length).toBeGreaterThan(0);
      expect(draft.fullSteps.length).toBeGreaterThan(0);
    }
  });
});
