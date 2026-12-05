import { readWorkbookSheets, parseCsv, type RawRow } from "@/lib/importFile";

export interface ProductImportRows {
  products: RawRow[];
  items: RawRow[];
}

const PRODUCT_SHEETS = ["products", "product"];
const ITEM_SHEETS = ["productitems", "product_items", "items", "item"];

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
 * Reads the two tables of a product export (.xlsx with a Products sheet and
 * a ProductItems sheet). The first sheet is taken as the product list when
 * no name matches, so hand-made workbooks also work.
 */
export async function parseProductsWorkbook(
  file: File,
): Promise<ProductImportRows> {
  const sheets = await readWorkbookSheets(file);
  const names = Object.keys(sheets);

  const products = pickSheet(sheets, PRODUCT_SHEETS) ?? sheets[names[0]];
  const items =
    pickSheet(sheets, ITEM_SHEETS) ??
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
