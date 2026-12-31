import {
  saveDatasetsAsCsv,
  saveDatasetsAsExcel,
  type ExportDataset,
} from "@/lib/exportDataset";
import { listProducts } from "../api/products.api";

type Product = Awaited<ReturnType<typeof listProducts>>[number];

const PRODUCT_COLUMNS = ["id", "code", "name", "price", "stock"] as const;

// One row per bundle line: the import reads these two tables back, resolves
// `item` by name inside `line_type` and rebuilds the bundle.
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

/** Builds the two product datasets (Products, ProductItems). */
export async function buildProductsDatasets(): Promise<ExportDataset[]> {
  const products = await listProducts();
  return [
    {
      sheetName: "Products",
      fileName: "products.csv",
      columns: [...PRODUCT_COLUMNS],
      rows: products.map(toProductRow),
    },
    {
      sheetName: "ProductItems",
      fileName: "products_items.csv",
      columns: [...ITEM_COLUMNS],
      rows: products.flatMap(toItemRows),
    },
  ];
}

export async function exportProductsCsv(): Promise<string | null> {
  return saveDatasetsAsCsv(await buildProductsDatasets());
}

export async function exportProductsExcel(): Promise<string | null> {
  return saveDatasetsAsExcel(await buildProductsDatasets(), "products.xlsx");
}
