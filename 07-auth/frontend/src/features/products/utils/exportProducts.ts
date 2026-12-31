import { saveFileAs } from "@/lib/saveFile";
import { listProducts } from "../api/products.api";

export async function exportProductsCsv(): Promise<string | null> {
  const [products, { default: Papa }] = await Promise.all([
    listProducts(),
    import("papaparse"),
  ]);

  const csv = Papa.unparse(products, {
    columns: ["id", "code", "name", "price", "stock"],
  });

  return saveFileAs({
    defaultName: "products.csv",
    filters: [{ name: "CSV", extensions: ["csv"] }],
    content: new TextEncoder().encode(csv),
  });
}

async function buildProductsWorkbook(): Promise<{ XLSX: typeof import("xlsx"); workbook: import("xlsx").WorkBook }> {
  const [products, XLSX] = await Promise.all([listProducts(), import("xlsx")]);

  const workbook = XLSX.utils.book_new();

  const worksheet = XLSX.utils.json_to_sheet(products, {
    header: ["id", "code", "name", "price", "stock"],
  });
  XLSX.utils.book_append_sheet(workbook, worksheet, "Products");

  return { XLSX, workbook };
}

export async function exportProductsExcel(): Promise<string | null> {
  const { XLSX, workbook } = await buildProductsWorkbook();

  const buffer = XLSX.write(workbook, { bookType: "xlsx", type: "array" });

  return saveFileAs({
    defaultName: "products.xlsx",
    filters: [{ name: "Excel", extensions: ["xlsx"] }],
    content: new Uint8Array(buffer),
  });
}

export async function exportProductsOds(): Promise<string | null> {
  const { XLSX, workbook } = await buildProductsWorkbook();

  const buffer = XLSX.write(workbook, { bookType: "ods", type: "array" });

  return saveFileAs({
    defaultName: "products.ods",
    filters: [{ name: "OpenDocument Spreadsheet", extensions: ["ods"] }],
    content: new Uint8Array(buffer),
  });
}
