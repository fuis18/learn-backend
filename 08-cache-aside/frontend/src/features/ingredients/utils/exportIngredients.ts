import { saveFileAs } from "@/lib/saveFile";
import { listIngredients } from "../api/ingredients.api";

// The columns mirror what the import dialog understands (unitId / unit /
// unit_type / stock), so an exported file can be imported back as-is.
const COLUMNS = [
  "id",
  "name",
  "stock",
  "unitId",
  "unit",
  "unit_type",
  "price_per_unit",
  "presentation_count",
] as const;

const toExportRow = (item: Awaited<ReturnType<typeof listIngredients>>[number]) => ({
  id: item.id,
  name: item.name,
  stock: item.stock,
  unitId: item.unitId,
  unit: item.unit.abbreviation,
  unit_type: item.unit.unitType,
  price_per_unit: item.pricePerUnit,
  presentation_count: item.presentationCount,
});

export async function exportIngredientsCsv(): Promise<string | null> {
  const [items, { default: Papa }] = await Promise.all([
    listIngredients(),
    import("papaparse"),
  ]);

  const csv = Papa.unparse(items.map(toExportRow), { columns: [...COLUMNS] });

  return saveFileAs({
    defaultName: "ingredients.csv",
    filters: [{ name: "CSV", extensions: ["csv"] }],
    content: new TextEncoder().encode(csv),
  });
}

export async function exportIngredientsExcel(): Promise<string | null> {
  const [items, XLSX] = await Promise.all([listIngredients(), import("xlsx")]);

  const worksheet = XLSX.utils.json_to_sheet(items.map(toExportRow), {
    header: [...COLUMNS],
  });
  const workbook = XLSX.utils.book_new();
  XLSX.utils.book_append_sheet(workbook, worksheet, "Ingredients");

  const buffer = XLSX.write(workbook, { bookType: "xlsx", type: "array" });

  return saveFileAs({
    defaultName: "ingredients.xlsx",
    filters: [{ name: "Excel", extensions: ["xlsx"] }],
    content: new Uint8Array(buffer),
  });
}
