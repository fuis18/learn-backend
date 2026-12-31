import { ZodError } from "zod";
import { ApiError } from "./api";
import { getErrorMessage } from "./errors";

/** One row of a CSV file or an Excel sheet, keyed by its header. */
export type RawRow = Record<string, string>;

export const ACCEPTED_EXTENSIONS = [".csv", ".xlsx", ".xls", ".ods"];

/** Lowercases and strips whitespace so file and sheet names match loosely. */
export function normalizeName(name: string): string {
  return name.trim().toLowerCase().replace(/\s+/g, "");
}

export function getFileExtension(name: string): string {
  // Defensive: a file input can hand us something that is not a File (a
  // stringified value), and a crash here would take the dialog down.
  const value = typeof name === "string" ? name : "";
  return value.slice(value.lastIndexOf(".")).toLowerCase();
}

export function isAcceptedFile(file: File): boolean {
  return ACCEPTED_EXTENSIONS.includes(getFileExtension(file.name));
}

/**
 * Reads one cell of a row by any of several column aliases, case and
 * whitespace insensitive, ignoring empty values. Returns "" when no alias
 * matches, so callers can fall back to the next source.
 */
export function pick(row: RawRow, ...keys: string[]): string {
  const entries = Object.entries(row).map(
    ([key, value]) => [key.trim().toLowerCase(), value] as const,
  );
  for (const key of keys) {
    const found = entries.find(([name]) => name === key.toLowerCase());
    if (found && String(found[1]).trim() !== "") return String(found[1]).trim();
  }
  return "";
}

/** True when every cell of the row is empty (Excel loves emitting these). */
export function isBlankRow(row: RawRow): boolean {
  return Object.values(row).every((value) => String(value).trim() === "");
}

/** Row + file context used to turn a validation failure into a readable error. */
export function rowError(label: string, message: string): Error {
  return new Error(`${label}: ${message}`);
}

export function readAsArrayBuffer(file: File): Promise<ArrayBuffer> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = (e) => resolve(e.target?.result as ArrayBuffer);
    reader.onerror = () => reject(new Error("Error reading file"));
    reader.readAsArrayBuffer(file);
  });
}

export async function parseCsv(file: File): Promise<RawRow[]> {
  const { default: Papa } = await import("papaparse");

  return new Promise((resolve, reject) => {
    Papa.parse<RawRow>(file, {
      header: true,
      skipEmptyLines: true,
      complete: (results) => resolve(results.data),
      error: (err: Error) => reject(err),
    });
  });
}

export async function parseExcel(file: File): Promise<RawRow[]> {
  const [XLSX, buffer] = await Promise.all([
    import("xlsx"),
    readAsArrayBuffer(file),
  ]);

  // SheetJS reads .xlsx, .xls and .ods workbooks alike: the extension only
  // decides how the file reaches this branch, the parsing is identical.
  const workbook = XLSX.read(new Uint8Array(buffer), { type: "array" });
  const sheet = workbook.Sheets[workbook.SheetNames[0]];
  return XLSX.utils.sheet_to_json<RawRow>(sheet, { defval: "" });
}

/**
 * Reads a single-table file (.csv or the first sheet of .xlsx/.xls/.ods) into
 * rows. Multi-sheet files use `readWorkbookSheets` instead.
 */
export async function parseTableFile(file: File): Promise<RawRow[]> {
  const ext = getFileExtension(file.name);

  if (ext === ".csv") return parseCsv(file);
  if (ext === ".xlsx" || ext === ".xls" || ext === ".ods")
    return parseExcel(file);

  throw new Error(`Unsupported format: ${ext}`);
}

/** Reads every sheet of an Excel or ODS file, keyed by sheet name. */
export async function readWorkbookSheets(
  file: File,
): Promise<Record<string, RawRow[]>> {
  const ext = getFileExtension(file.name);
  if (ext !== ".xlsx" && ext !== ".xls" && ext !== ".ods") {
    throw new Error(`Unsupported format: ${ext}`);
  }

  const [XLSX, buffer] = await Promise.all([
    import("xlsx"),
    readAsArrayBuffer(file),
  ]);

  const workbook = XLSX.read(new Uint8Array(buffer), { type: "array" });
  const sheets: Record<string, RawRow[]> = {};
  for (const name of workbook.SheetNames) {
    sheets[name] = XLSX.utils.sheet_to_json<RawRow>(workbook.Sheets[name], {
      defval: "",
    });
  }
  return sheets;
}

/**
 * Turns any thrown value into the message an import dialog should show.
 *
 * The backend phrases 400/409 responses for humans, so those are kept as-is.
 * Validation problems (zod) and plain `Error`s raised while resolving a row
 * carry the useful detail and must never be replaced by a generic fallback:
 * hiding them is what made imports look like they "always fail" while the
 * rows actually landed in the database.
 */
export function formatImportError(err: unknown, fallback: string): string {
  if (err instanceof ApiError) {
    return getErrorMessage(err, fallback);
  }

  if (err instanceof ZodError) {
    const issues = err.issues.map(
      (issue) => `${issue.path.join(".") || "row"}: ${issue.message}`,
    );
    return issues.slice(0, 3).join(" | ") || fallback;
  }

  if (err instanceof Error && err.message.trim()) {
    return err.message;
  }

  return getErrorMessage(err, fallback);
}
