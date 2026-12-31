import {
  normalizeName,
  parseCsv,
  readWorkbookSheets,
  type RawRow,
} from "@/lib/importFile";

export interface RecipeImportRows {
  recipes: RawRow[];
  steps: RawRow[];
  ingredients: RawRow[];
}

export type RecipeCategory = keyof RecipeImportRows;

const RECIPE_SHEET_ALIASES: Record<RecipeCategory, string[]> = {
  recipes: ["recipes", "recipe"],
  steps: ["steps", "recipe_steps", "recipesteps"],
  ingredients: [
    "ingredients",
    "recipe_ingredients",
    "recipeingredients",
  ],
};

/**
 * Picks one recipe table from an already-read workbook, by category. Sheet
 * names are matched case and space insensitively, so hand-made workbooks
 * work too.
 */
export function pickRecipeSheet(
  sheets: Record<string, RawRow[]>,
  category: RecipeCategory,
): RawRow[] | undefined {
  const candidates = RECIPE_SHEET_ALIASES[category].map(normalizeName);
  const entry = Object.entries(sheets).find(([name]) =>
    candidates.includes(normalizeName(name)),
  );
  return entry?.[1];
}

/** Reads one recipe table from a workbook, failing when the sheet is missing. */
export function parseRecipeSheet(
  sheets: Record<string, RawRow[]>,
  category: RecipeCategory,
): RawRow[] {
  const rows = pickRecipeSheet(sheets, category);
  if (!rows) {
    throw new Error(
      `The workbook must contain a ${category} sheet (Recipes / Steps / Ingredients).`,
    );
  }
  return rows;
}

/** Reads a single category sheet from an Excel workbook file. */
export async function parseRecipeCategorySheet(
  file: File,
  category: RecipeCategory,
): Promise<RawRow[]> {
  const sheets = await readWorkbookSheets(file);
  return parseRecipeSheet(sheets, category);
}

/** Reads one recipe category CSV file (recipes, steps or ingredients). */
export async function parseRecipeCategoryCsv(file: File): Promise<RawRow[]> {
  return parseCsv(file);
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

  const recipes = pickRecipeSheet(sheets, "recipes");
  const steps = pickRecipeSheet(sheets, "steps");
  const ingredients = pickRecipeSheet(sheets, "ingredients");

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
