import { saveFileAs } from "@/lib/saveFile";
import { listIngredients } from "../api/ingredients.api";
import { listInventory } from "@/features/inventory/api/inventory.api";

// The columns mirror what the import dialog understands, so an exported file
// can be imported back as-is.
const INGREDIENT_COLUMNS = [
  "id",
  "name",
  "stock",
  "unitId",
  "unit",
  "unit_type",
  "price_per_unit",
  "presentation_count",
] as const;

const INVENTORY_COLUMNS = [
  "id",
  "name",
  "ingredientId",
  "ingredientName",
  "packageQuantity",
  "unitId",
  "unit",
  "price",
] as const;

const toIngredientRow = (
  item: Awaited<ReturnType<typeof listIngredients>>[number],
) => ({
  id: item.id,
  name: item.name,
  stock: item.stock,
  unitId: item.unitId,
  unit: item.unit.abbreviation,
  unit_type: item.unit.unitType,
  price_per_unit: item.pricePerUnit,
  presentation_count: item.presentationCount,
});

const toInventoryRow = (
  item: Awaited<ReturnType<typeof listInventory>>[number],
) => ({
  id: item.id,
  name: item.name,
  ingredientId: item.ingredientId,
  ingredientName: item.ingredient.name,
  packageQuantity: item.packageQuantity,
  unitId: item.unitId,
  unit: item.unit.abbreviation,
  price: item.price,
});

/** Saves both tables of the catalog as two CSV files (like the products export). */
export async function exportCatalogCsv(): Promise<string | null> {
  const [ingredients, inventory, { default: Papa }] = await Promise.all([
    listIngredients(),
    listInventory(),
    import("papaparse"),
  ]);

  const ingredientsCsv = Papa.unparse(ingredients.map(toIngredientRow), {
    columns: [...INGREDIENT_COLUMNS],
  });
  const inventoryCsv = Papa.unparse(inventory.map(toInventoryRow), {
    columns: [...INVENTORY_COLUMNS],
  });

  const csvFilter = [{ name: "CSV", extensions: ["csv"] }];

  const name1 = await saveFileAs({
    defaultName: "ingredients.csv",
    filters: csvFilter,
    content: new TextEncoder().encode(ingredientsCsv),
  });

  const name2 = await saveFileAs({
    defaultName: "inventory.csv",
    filters: csvFilter,
    content: new TextEncoder().encode(inventoryCsv),
  });

  const saved = [name1, name2].filter(Boolean);
  return saved.length ? saved.join(" + ") : null;
}

async function buildCatalogWorkbook(): Promise<{
  XLSX: typeof import("xlsx");
  workbook: import("xlsx").WorkBook;
}> {
  const [ingredients, inventory, XLSX] = await Promise.all([
    listIngredients(),
    listInventory(),
    import("xlsx"),
  ]);

  const workbook = XLSX.utils.book_new();

  const ingredientsSheet = XLSX.utils.json_to_sheet(
    ingredients.map(toIngredientRow),
    { header: [...INGREDIENT_COLUMNS] },
  );
  XLSX.utils.book_append_sheet(workbook, ingredientsSheet, "Ingredients");

  const inventorySheet = XLSX.utils.json_to_sheet(
    inventory.map(toInventoryRow),
    { header: [...INVENTORY_COLUMNS] },
  );
  XLSX.utils.book_append_sheet(workbook, inventorySheet, "Inventory");

  return { XLSX, workbook };
}

/** Saves both tables of the catalog as one workbook with two sheets. */
export async function exportCatalogExcel(): Promise<string | null> {
  const { XLSX, workbook } = await buildCatalogWorkbook();

  const buffer = XLSX.write(workbook, { bookType: "xlsx", type: "array" });

  return saveFileAs({
    defaultName: "catalog.xlsx",
    filters: [{ name: "Excel", extensions: ["xlsx"] }],
    content: new Uint8Array(buffer),
  });
}

/** Saves both tables of the catalog as one OpenDocument spreadsheet. */
export async function exportCatalogOds(): Promise<string | null> {
  const { XLSX, workbook } = await buildCatalogWorkbook();

  const buffer = XLSX.write(workbook, { bookType: "ods", type: "array" });

  return saveFileAs({
    defaultName: "catalog.ods",
    filters: [{ name: "OpenDocument Spreadsheet", extensions: ["ods"] }],
    content: new Uint8Array(buffer),
  });
}
