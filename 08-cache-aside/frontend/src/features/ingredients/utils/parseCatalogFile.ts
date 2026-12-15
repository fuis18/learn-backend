import { parseCsv, readWorkbookSheets, type RawRow } from "@/lib/importFile";

/** The two tables of a catalog export: ingredients and their presentations. */
export interface CatalogImportRows {
  ingredients: RawRow[];
  inventory: RawRow[];
}

const INGREDIENT_SHEETS = ["ingredients", "ingredient"];
const INVENTORY_SHEETS = [
  "inventory",
  "inventories",
  "presentations",
  "presentation",
];

function pickSheet(
  sheets: Record<string, RawRow[]>,
  candidates: string[],
): RawRow[] | undefined {
  const entry = Object.entries(sheets).find(([name]) =>
    candidates.includes(name.trim().toLowerCase().replace(/\s+/g, "")),
  );
  return entry?.[1];
}

/**
 * Reads the two tables of a catalog export (.xlsx with an Ingredients sheet
 * and an Inventory sheet). The first sheet is taken as the ingredient list
 * when no name matches, so hand-made workbooks also work.
 */
export async function parseCatalogWorkbook(
  file: File,
): Promise<CatalogImportRows> {
  const sheets = await readWorkbookSheets(file);
  const names = Object.keys(sheets);

  const ingredients = pickSheet(sheets, INGREDIENT_SHEETS) ?? sheets[names[0]];
  const inventory =
    pickSheet(sheets, INVENTORY_SHEETS) ??
    Object.entries(sheets).find(([name]) => {
      const key = name.trim().toLowerCase();
      return key.includes("inventor") || key.includes("presentation");
    })?.[1];

  if (!ingredients || !inventory) {
    throw new Error(
      "The workbook must contain an ingredients sheet and an inventory sheet (Ingredients / Inventory).",
    );
  }

  return { ingredients, inventory };
}

/** Reads the two CSV files of a catalog export (ingredients + inventory). */
export async function parseCatalogCsvFiles(files: {
  ingredients: File;
  inventory: File;
}): Promise<CatalogImportRows> {
  const [ingredients, inventory] = await Promise.all([
    parseCsv(files.ingredients),
    parseCsv(files.inventory),
  ]);
  return { ingredients, inventory };
}
