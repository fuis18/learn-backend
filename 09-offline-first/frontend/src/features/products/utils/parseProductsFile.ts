import {
  normalizeName,
  parseCsv,
  readWorkbookSheets,
  type RawRow,
} from "@/lib/importFile";

export interface ProductImportRows {
  products: RawRow[];
  items: RawRow[];
}

export type ProductCategory = keyof ProductImportRows;

const PRODUCT_SHEET_ALIASES: Record<ProductCategory, string[]> = {
  products: ["products", "product"],
  items: ["productitems", "product_items", "items", "item"],
};

/**
 * Picks one product table from an already-read workbook, by category.
 */
export function pickProductSheet(
  sheets: Record<string, RawRow[]>,
  category: ProductCategory,
): RawRow[] | undefined {
  const candidates = PRODUCT_SHEET_ALIASES[category].map(normalizeName);
  const entry = Object.entries(sheets).find(([name]) =>
    candidates.includes(normalizeName(name)),
  );
  return entry?.[1];
}

/** Reads one product table from a workbook, failing when the sheet is missing. */
export function parseProductSheet(
  sheets: Record<string, RawRow[]>,
  category: ProductCategory,
): RawRow[] {
  const rows = pickProductSheet(sheets, category);
  if (!rows) {
    throw new Error(
      `The workbook must contain a ${category} sheet (Products / ProductItems).`,
    );
  }
  return rows;
}

/** Reads a single category sheet from an Excel workbook file. */
export async function parseProductCategorySheet(
  file: File,
  category: ProductCategory,
): Promise<RawRow[]> {
  const sheets = await readWorkbookSheets(file);
  return parseProductSheet(sheets, category);
}

/** Reads one product category CSV file (products or items). */
export async function parseProductCategoryCsv(file: File): Promise<RawRow[]> {
  return parseCsv(file);
}

/**
 * Reads the two tables of a product export (.xlsx with a Products sheet and
 * a ProductItems sheet). The first sheet is taken as the product list when
 * no name matches, so hand-made workbooks also work.
 */
export async function parseProductsWorkbook(
  file: File,
): Promise<ProductImportRows> {
  const sheets = await readWorkbookSheets(file);
  const names = Object.keys(sheets);

  const products = pickProductSheet(sheets, "products") ?? sheets[names[0]];
  const items =
    pickProductSheet(sheets, "items") ??
    Object.entries(sheets).find(([name]) =>
      name.toLowerCase().includes("item"),
    )?.[1];

  if (!products || !items) {
    throw new Error(
      "The workbook must contain a products sheet and an items sheet (Products / ProductItems).",
    );
  }

  return { products, items };
}

/** Reads the two CSV files of a product export (products + items). */
export async function parseProductsCsvFiles(files: {
  products: File;
  items: File;
}): Promise<ProductImportRows> {
  const [products, items] = await Promise.all([
    parseCsv(files.products),
    parseCsv(files.items),
  ]);
  return { products, items };
}
