import { saveFileAs } from "@/lib/saveFile";
import { listProducts } from "../api/products.api";

type Product = Awaited<ReturnType<typeof listProducts>>[number];

const PRODUCT_COLUMNS = ["id", "code", "name", "price", "stock"] as const;

// One row per bundle line: the import reads these two tables back, resolves
// `item` by name inside `line_type` and rebuilds the bundle. An ingredient
// line carries its quantity in the ingredient's base unit.
const ITEM_COLUMNS = [
  "product_code",
  "product_name",
  "line_type",
  "item",
  "quantity",
  "unit_price",
  "line_total",
] as const;

const toProductRow = (product: Product) => ({
  id: product.id,
  code: product.code,
  name: product.name,
  price: product.price,
  stock: product.stock,
});

const toItemRows = (product: Product) =>
  product.items.map((item) => ({
    product_code: product.code,
    product_name: product.name,
    line_type: item.lineType,
    item: item.recipeName ?? item.ingredientName ?? "",
    quantity: item.quantity,
    unit_price: item.unitPrice,
    line_total: item.lineTotal,
  }));

export async function exportProductsCsv(): Promise<string | null> {
  const [products, { default: Papa }] = await Promise.all([
    listProducts(),
    import("papaparse"),
  ]);

  const productsCsv = Papa.unparse(products.map(toProductRow), {
    columns: [...PRODUCT_COLUMNS],
  });
  const itemsCsv = Papa.unparse(products.flatMap(toItemRows), {
    columns: [...ITEM_COLUMNS],
  });

  const csvFilter = [{ name: "CSV", extensions: ["csv"] }];

  const name1 = await saveFileAs({
    defaultName: "products.csv",
    filters: csvFilter,
    content: new TextEncoder().encode(productsCsv),
  });

  const name2 = await saveFileAs({
    defaultName: "products_items.csv",
    filters: csvFilter,
    content: new TextEncoder().encode(itemsCsv),
  });

  const saved = [name1, name2].filter(Boolean);
  return saved.length ? saved.join(" + ") : null;
}

async function buildProductsWorkbook(): Promise<{
  XLSX: typeof import("xlsx");
  workbook: import("xlsx").WorkBook;
}> {
  const [products, XLSX] = await Promise.all([listProducts(), import("xlsx")]);

  const workbook = XLSX.utils.book_new();

  const productsSheet = XLSX.utils.json_to_sheet(products.map(toProductRow), {
    header: [...PRODUCT_COLUMNS],
  });
  XLSX.utils.book_append_sheet(workbook, productsSheet, "Products");

  const itemsSheet = XLSX.utils.json_to_sheet(products.flatMap(toItemRows), {
    header: [...ITEM_COLUMNS],
  });
  XLSX.utils.book_append_sheet(workbook, itemsSheet, "ProductItems");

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
