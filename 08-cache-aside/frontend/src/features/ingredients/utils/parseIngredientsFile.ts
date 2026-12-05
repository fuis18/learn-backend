import { parseTableFile, type RawRow } from "@/lib/importFile";

export type RawIngredientRow = RawRow;

/**
 * Reads an ingredient catalog file (.csv, .xlsx, .xls) into rows. The actual
 * cell reading lives in `@/lib/importFile` so every import dialog accepts the
 * same formats and reports the same errors.
 */
export async function parseIngredientsFile(
  file: File,
): Promise<RawIngredientRow[]> {
  return parseTableFile(file);
}
