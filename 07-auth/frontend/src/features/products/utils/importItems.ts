import type { ImportItem } from "../types/products.types";
import type { RawProductRow } from "./parseProductsFile";

/**
 * Turns parsed rows (CSV or workbook) into the payload of the single
 * `POST /api/products` request: `{ values }` validates the whole file and
 * upserts by code in one transaction.
 *
 * Cells are strings after `parseProductsFile`, but every value is coerced
 * here too: SheetJS hands back numbers for numeric columns, and calling
 * `.trim()` on one throws a `TypeError` that aborts the whole import. The
 * CSV path never showed it because PapaParse always returns strings, which
 * is exactly why the two formats must be interchangeable.
 */
export function buildImportItems(rows: RawProductRow[]): ImportItem[] {
  return rows.map((row) => ({
    code: String(row.code ?? "").trim(),
    name: String(row.name ?? ""),
    price: Number(row.price),
    // The file may carry an optional stock column: without it the
    // existing stock stays untouched and new products start at 0 (the
    // database default too).
    stock:
      row.stock == null || String(row.stock).trim() === ""
        ? null
        : Number(row.stock),
  }));
}
