export type RawIngredientRow = Record<string, string>;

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

async function parseExcel(file: File): Promise<RawIngredientRow[]> {
  const [XLSX, buffer] = await Promise.all([
    import("xlsx"),
    readAsArrayBuffer(file),
  ]);

  const workbook = XLSX.read(new Uint8Array(buffer), { type: "array" });
  const sheet = workbook.Sheets[workbook.SheetNames[0]];
  return XLSX.utils.sheet_to_json<RawIngredientRow>(sheet, { defval: "" });
}

async function parseCsv(file: File): Promise<RawIngredientRow[]> {
  const { default: Papa } = await import("papaparse");

  return new Promise((resolve, reject) => {
    Papa.parse<RawIngredientRow>(file, {
      header: true,
      skipEmptyLines: true,
      complete: (results) => resolve(results.data),
      error: (err: Error) => reject(err),
    });
  });
}

export async function parseIngredientsFile(
  file: File,
): Promise<RawIngredientRow[]> {
  const ext = getFileExtension(file.name);

  if (ext === ".csv") return parseCsv(file);
  if (ext === ".xlsx" || ext === ".xls") return parseExcel(file);

  throw new Error(`Unsupported format: ${ext}`);
}
