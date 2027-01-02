export type RawProductRow = Record<string, string>;

function getFileExtension(name: string): string {
  return name.slice(name.lastIndexOf(".")).toLowerCase();
}

function readAsArrayBuffer(file: File): Promise<ArrayBuffer> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = (e) => resolve(e.target?.result as ArrayBuffer);
    reader.onerror = () => reject(new Error("Error reading file"));
    reader.readAsArrayBuffer(file);
  });
}

/**
 * Every cell arrives as a string, exactly like the PapaParse path.
 *
 * SheetJS keeps the cell type: a numeric column (price, stock) comes back as
 * a `number`, a boolean as a `boolean`, an empty cell as `""`. Callers do
 * `.trim()` on these values, so a workbook would crash where the same data in
 * a CSV works. Normalising here keeps both formats interchangeable.
 */
function stringifyCells(rows: Record<string, unknown>[]): RawProductRow[] {
  return rows.map((row) => {
    const flat: RawProductRow = {};
    for (const [key, value] of Object.entries(row)) {
      flat[key] = value == null ? "" : String(value);
    }
    return flat;
  });
}

async function parseExcel(file: File): Promise<RawProductRow[]> {
  const [XLSX, buffer] = await Promise.all([
    import("xlsx"),
    readAsArrayBuffer(file),
  ]);

  // SheetJS reads .xlsx, .xls and .ods workbooks alike: the extension only
  // decides how the file reaches this branch, the parsing is identical.
  const workbook = XLSX.read(new Uint8Array(buffer), { type: "array" });
  const sheet = workbook.Sheets[workbook.SheetNames[0]];
  const rows = XLSX.utils.sheet_to_json<Record<string, unknown>>(sheet, {
    defval: "",
  });
  return stringifyCells(rows);
}

async function parseCsv(file: File): Promise<RawProductRow[]> {
  const { default: Papa } = await import("papaparse");

  return new Promise((resolve, reject) => {
    Papa.parse<RawProductRow>(file, {
      header: true,
      skipEmptyLines: true,
      complete: (results) => resolve(results.data),
      error: (err: Error) => reject(err),
    });
  });
}

export async function parseProductsFile(file: File): Promise<RawProductRow[]> {
  const ext = getFileExtension(file.name);

  if (ext === ".csv") return parseCsv(file);
  if (ext === ".xlsx" || ext === ".xls" || ext === ".ods")
    return parseExcel(file);

  throw new Error(`Unsupported format: ${ext}`);
}
