import { parseTableFile, type RawRow } from "@/lib/importFile";

export type RawInventoryRow = RawRow;

/**
 * Reads an inventory catalog file (.csv, .xlsx, .xls) into rows. The actual
 * cell reading lives in `@/lib/importFile` so every import dialog accepts the
 * same formats and reports the same errors.
 */
export async function parseInventoryFile(
  file: File,
): Promise<RawInventoryRow[]> {
  return parseTableFile(file);
}
