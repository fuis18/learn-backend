import {
  saveDatasetsAsCsv,
  saveDatasetsAsExcel,
  type ExportDataset,
} from "@/lib/exportDataset";
import { listRecipes } from "../api/recipes.api";

type Recipe = Awaited<ReturnType<typeof listRecipes>>[number];

// Round-trip columns: the import reads exactly these headers back. Derived
// values (total_price, line_total, duration totals) are left out on purpose.
const RECIPE_COLUMNS = [
  "id",
  "name",
  "description",
  "serving_size",
  "level",
  "tags",
] as const;

const STEP_COLUMNS = [
  "recipe",
  "step_number",
  "type",
  "instruction",
  "sub_recipe",
  "duration_min",
  "notes",
] as const;

const INGREDIENT_COLUMNS = [
  "recipe",
  "position",
  "ingredient",
  "quantity",
  "unit",
  "notes",
  "optional",
] as const;

const toRecipeRow = (recipe: Recipe) => ({
  id: recipe.id,
  name: recipe.name,
  description: recipe.description,
  serving_size: recipe.servingSize,
  level: recipe.level,
  tags: recipe.tags.join("|"),
});

const toStepRows = (recipe: Recipe) =>
  recipe.steps.map((step) => ({
    recipe: recipe.name,
    step_number: step.stepNumber,
    type: step.type,
    instruction: step.type === "instruction" ? step.instruction : "",
    sub_recipe:
      step.type === "subrecipe"
        ? (step.subRecipeName ?? String(step.subRecipeId))
        : "",
    duration_min: step.durationMin ?? 0,
    notes: step.notes ?? "",
  }));

const toIngredientRows = (recipe: Recipe) =>
  recipe.ingredients.map((ingredient, index) => ({
    recipe: recipe.name,
    position: index + 1,
    ingredient: ingredient.name,
    quantity: ingredient.quantity,
    unit: ingredient.unit,
    notes: ingredient.notes ?? "",
    optional: ingredient.optional,
  }));

/** Builds the three recipe datasets (Recipes, Steps, Ingredients). */
export async function buildRecipesDatasets(): Promise<ExportDataset[]> {
  const recipes = await listRecipes();
  return [
    {
      sheetName: "Recipes",
      fileName: "recipes.csv",
      columns: [...RECIPE_COLUMNS],
      rows: recipes.map(toRecipeRow),
    },
    {
      sheetName: "Steps",
      fileName: "recipe_steps.csv",
      columns: [...STEP_COLUMNS],
      rows: recipes.flatMap(toStepRows),
    },
    {
      sheetName: "Ingredients",
      fileName: "recipe_ingredients.csv",
      columns: [...INGREDIENT_COLUMNS],
      rows: recipes.flatMap(toIngredientRows),
    },
  ];
}

export async function exportRecipesCsv(): Promise<string | null> {
  return saveDatasetsAsCsv(await buildRecipesDatasets());
}

export async function exportRecipesExcel(): Promise<string | null> {
  return saveDatasetsAsExcel(await buildRecipesDatasets(), "recipes.xlsx");
}
