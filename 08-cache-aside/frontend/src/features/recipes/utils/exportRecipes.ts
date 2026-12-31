import { saveFileAs } from "@/lib/saveFile";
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

export async function exportRecipesCsv(): Promise<string | null> {
  const [recipes, { default: Papa }] = await Promise.all([
    listRecipes(),
    import("papaparse"),
  ]);

  const recipesCsv = Papa.unparse(recipes.map(toRecipeRow), {
    columns: [...RECIPE_COLUMNS],
  });
  const stepsCsv = Papa.unparse(recipes.flatMap(toStepRows), {
    columns: [...STEP_COLUMNS],
  });
  const ingredientsCsv = Papa.unparse(recipes.flatMap(toIngredientRows), {
    columns: [...INGREDIENT_COLUMNS],
  });

  const csvFilter = [{ name: "CSV", extensions: ["csv"] }];

  const name1 = await saveFileAs({
    defaultName: "recipes.csv",
    filters: csvFilter,
    content: new TextEncoder().encode(recipesCsv),
  });

  const name2 = await saveFileAs({
    defaultName: "recipe_steps.csv",
    filters: csvFilter,
    content: new TextEncoder().encode(stepsCsv),
  });

  const name3 = await saveFileAs({
    defaultName: "recipe_ingredients.csv",
    filters: csvFilter,
    content: new TextEncoder().encode(ingredientsCsv),
  });

  const saved = [name1, name2, name3].filter(Boolean);
  return saved.length ? saved.join(" + ") : null;
}

async function buildRecipesWorkbook(): Promise<{
  XLSX: typeof import("xlsx");
  workbook: import("xlsx").WorkBook;
}> {
  const [recipes, XLSX] = await Promise.all([listRecipes(), import("xlsx")]);

  const workbook = XLSX.utils.book_new();

  const recipesSheet = XLSX.utils.json_to_sheet(recipes.map(toRecipeRow), {
    header: [...RECIPE_COLUMNS],
  });
  XLSX.utils.book_append_sheet(workbook, recipesSheet, "Recipes");

  const stepsSheet = XLSX.utils.json_to_sheet(recipes.flatMap(toStepRows), {
    header: [...STEP_COLUMNS],
  });
  XLSX.utils.book_append_sheet(workbook, stepsSheet, "Steps");

  const ingredientsSheet = XLSX.utils.json_to_sheet(
    recipes.flatMap(toIngredientRows),
    { header: [...INGREDIENT_COLUMNS] },
  );
  XLSX.utils.book_append_sheet(workbook, ingredientsSheet, "Ingredients");

  return { XLSX, workbook };
}

export async function exportRecipesExcel(): Promise<string | null> {
  const { XLSX, workbook } = await buildRecipesWorkbook();

  const buffer = XLSX.write(workbook, { bookType: "xlsx", type: "array" });

  return saveFileAs({
    defaultName: "recipes.xlsx",
    filters: [{ name: "Excel", extensions: ["xlsx"] }],
    content: new Uint8Array(buffer),
  });
}

export async function exportRecipesOds(): Promise<string | null> {
  const { XLSX, workbook } = await buildRecipesWorkbook();

  const buffer = XLSX.write(workbook, { bookType: "ods", type: "array" });

  return saveFileAs({
    defaultName: "recipes.ods",
    filters: [{ name: "OpenDocument Spreadsheet", extensions: ["ods"] }],
    content: new Uint8Array(buffer),
  });
}
