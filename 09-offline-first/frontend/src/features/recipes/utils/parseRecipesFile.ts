import { readWorkbookSheets, parseCsv, type RawRow } from "@/lib/importFile";

export interface RecipeImportRows {
  recipes: RawRow[];
  steps: RawRow[];
  ingredients: RawRow[];
}

const RECIPE_SHEETS = ["recipes", "recipe"];
const STEP_SHEETS = ["steps", "recipe_steps", "recipesteps"];
const INGREDIENT_SHEETS = [
  "ingredients",
  "recipe_ingredients",
  "recipeingredients",
];

const normalize = (name: string) =>
  name.trim().toLowerCase().replace(/\s+/g, "");

function pickSheet(
  sheets: Record<string, RawRow[]>,
  candidates: string[],
): RawRow[] | undefined {
  const entry = Object.entries(sheets).find(([name]) =>
    candidates.includes(normalize(name)),
  );
  return entry?.[1];
}

/**
 * Reads the three tables of a recipe export (.xlsx with Recipes, Steps and
 * Ingredients sheets). Sheet names are matched case and space insensitively,
 * so hand-made workbooks work too.
 */
export async function parseRecipesWorkbook(
  file: File,
): Promise<RecipeImportRows> {
  const sheets = await readWorkbookSheets(file);

  const recipes = pickSheet(sheets, RECIPE_SHEETS);
  const steps = pickSheet(sheets, STEP_SHEETS);
  const ingredients = pickSheet(sheets, INGREDIENT_SHEETS);

  if (!recipes || !steps || !ingredients) {
    throw new Error(
      "The workbook must contain Recipes, Steps and Ingredients sheets.",
    );
  }

  return { recipes, steps, ingredients };
}

/** Reads the three CSV files of a recipe export. */
export async function parseRecipesCsvFiles(files: {
  recipes: File;
  steps: File;
  ingredients: File;
}): Promise<RecipeImportRows> {
  const [recipes, steps, ingredients] = await Promise.all([
    parseCsv(files.recipes),
    parseCsv(files.steps),
    parseCsv(files.ingredients),
  ]);
  return { recipes, steps, ingredients };
}
