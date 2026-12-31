import {
  saveDatasetsAsCsv,
  saveDatasetsAsExcel,
  type ExportDataset,
} from "@/lib/exportDataset";
import { listIngredients } from "../api/ingredients.api";

// The columns mirror what the import dialog understands (stock, unitId /
// unit / unit_type), so an exported file can be imported back as-is.
// unit_cost is the derived cost of one unit through the cheapest offer.
const COLUMNS = [
  "id",
  "name",
  "stock",
  "unitId",
  "unit",
  "unit_type",
  "unit_cost",
] as const;

const toExportRow = (item: Awaited<ReturnType<typeof listIngredients>>[number]) => ({
  id: item.id,
  name: item.name,
  stock: item.stock,
  unitId: item.unitId,
  unit: item.unit.abbreviation,
  unit_type: item.unit.unitType,
  unit_cost: item.unitCost,
});

/** Builds the ingredients dataset (one sheet / one CSV file). */
export async function buildIngredientsDatasets(): Promise<ExportDataset[]> {
  const items = await listIngredients();
  return [
    {
      sheetName: "Ingredients",
      fileName: "ingredients.csv",
      columns: [...COLUMNS],
      rows: items.map(toExportRow),
    },
  ];
}

export async function exportIngredientsCsv(): Promise<string | null> {
  return saveDatasetsAsCsv(await buildIngredientsDatasets());
}

export async function exportIngredientsExcel(): Promise<string | null> {
  return saveDatasetsAsExcel(
    await buildIngredientsDatasets(),
    "ingredients.xlsx",
  );
}
