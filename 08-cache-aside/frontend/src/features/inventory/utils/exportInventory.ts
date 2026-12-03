import { saveFileAs } from "@/lib/saveFile";
import { listInventory } from "../api/inventory.api";

const COLUMNS = [
  "id",
  "name",
  "ingredientId",
  "ingredientName",
  "packageQuantity",
  "unitId",
  "unit",
  "price",
  "stock",
] as const;

const toExportRow = (item: Awaited<ReturnType<typeof listInventory>>[number]) => ({
  id: item.id,
  name: item.name,
  ingredientId: item.ingredientId,
  ingredientName: item.ingredient.name,
  packageQuantity: item.packageQuantity,
  unitId: item.unitId,
  unit: item.unit.abbreviation,
  price: item.price,
  stock: item.stock,
});

export async function exportInventoryCsv(): Promise<string | null> {
  const [items, { default: Papa }] = await Promise.all([
    listInventory(),
    import("papaparse"),
  ]);

  const csv = Papa.unparse(items.map(toExportRow), { columns: [...COLUMNS] });

  return saveFileAs({
    defaultName: "inventory.csv",
    filters: [{ name: "CSV", extensions: ["csv"] }],
    content: new TextEncoder().encode(csv),
  });
}

export async function exportInventoryExcel(): Promise<string | null> {
  const [items, XLSX] = await Promise.all([listInventory(), import("xlsx")]);

  const worksheet = XLSX.utils.json_to_sheet(items.map(toExportRow), {
    header: [...COLUMNS],
  });
  const workbook = XLSX.utils.book_new();
  XLSX.utils.book_append_sheet(workbook, worksheet, "Inventory");

  const buffer = XLSX.write(workbook, { bookType: "xlsx", type: "array" });

  return saveFileAs({
    defaultName: "inventory.xlsx",
    filters: [{ name: "Excel", extensions: ["xlsx"] }],
    content: new Uint8Array(buffer),
  });
}
