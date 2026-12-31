import { exportSales } from "../api/sales.api";
import { saveFileAs } from "@/lib/saveFile";

export async function exportSalesCsv(date?: {
  from?: string;
  to?: string;
  timeFrom?: string;
  timeTo?: string;
}): Promise<string | null> {
  // One request returns both sales and items for the current filter.
  const [{ default: Papa }, { sales, items }] = await Promise.all([
    import("papaparse"),
    exportSales(date),
  ]);

  const salesCsv = Papa.unparse(sales, {
    columns: ["id", "date", "total"],
  });
  const itemsCsv = Papa.unparse(items, {
    columns: [
      "id",
      "sale_id",
      "product_id",
      "code",
      "name",
      "quantity",
      "price_at_sale",
    ],
  });

  const csvFilter = [{ name: "CSV", extensions: ["csv"] }];

  const name1 = await saveFileAs({
    defaultName: "sales.csv",
    filters: csvFilter,
    content: new TextEncoder().encode(salesCsv),
  });

  const name2 = await saveFileAs({
    defaultName: "sales_details.csv",
    filters: csvFilter,
    content: new TextEncoder().encode(itemsCsv),
  });

  const saved = [name1, name2].filter(Boolean);
  return saved.length ? saved.join(" + ") : null;
}

async function buildSalesWorkbook(date?: {
  from?: string;
  to?: string;
  timeFrom?: string;
  timeTo?: string;
}): Promise<{ XLSX: typeof import("xlsx"); workbook: import("xlsx").WorkBook }> {
  // One request returns both sales and items for the current filter.
  const [XLSX, { sales, items }] = await Promise.all([
    import("xlsx"),
    exportSales(date),
  ]);

  const workbook = XLSX.utils.book_new();

  const salesSheet = XLSX.utils.json_to_sheet(sales, {
    header: ["id", "date", "total"],
  });
  XLSX.utils.book_append_sheet(workbook, salesSheet, "Sales");

  const itemsSheet = XLSX.utils.json_to_sheet(items, {
    header: [
      "id",
      "sale_id",
      "product_id",
      "code",
      "name",
      "quantity",
      "price_at_sale",
    ],
  });
  XLSX.utils.book_append_sheet(workbook, itemsSheet, "SaleDetails");

  return { XLSX, workbook };
}

export async function exportSalesExcel(date?: {
  from?: string;
  to?: string;
  timeFrom?: string;
  timeTo?: string;
}): Promise<string | null> {
  const { XLSX, workbook } = await buildSalesWorkbook(date);

  const buffer = XLSX.write(workbook, { bookType: "xlsx", type: "array" });

  return saveFileAs({
    defaultName: "sales.xlsx",
    filters: [{ name: "Excel", extensions: ["xlsx"] }],
    content: new Uint8Array(buffer),
  });
}

export async function exportSalesOds(date?: {
  from?: string;
  to?: string;
  timeFrom?: string;
  timeTo?: string;
}): Promise<string | null> {
  const { XLSX, workbook } = await buildSalesWorkbook(date);

  const buffer = XLSX.write(workbook, { bookType: "ods", type: "array" });

  return saveFileAs({
    defaultName: "sales.ods",
    filters: [{ name: "OpenDocument Spreadsheet", extensions: ["ods"] }],
    content: new Uint8Array(buffer),
  });
}
