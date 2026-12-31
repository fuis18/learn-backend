import { saveFileAs } from "@/lib/saveFile";

/** One exportable table: its CSV file name, Excel sheet name and rows. */
export interface ExportDataset {
  sheetName: string;
  fileName: string;
  columns: readonly string[];
  rows: Record<string, unknown>[];
}

const CSV_FILTER = [{ name: "CSV", extensions: ["csv"] }];
const EXCEL_FILTER = [{ name: "Excel", extensions: ["xlsx"] }];

/** Saves one CSV file per dataset and returns the joined saved names. */
export async function saveDatasetsAsCsv(
  datasets: ExportDataset[],
): Promise<string | null> {
  if (datasets.length === 0) return null;

  const { default: Papa } = await import("papaparse");
  const saved: string[] = [];

  for (const dataset of datasets) {
    const csv = Papa.unparse(dataset.rows, { columns: [...dataset.columns] });
    const name = await saveFileAs({
      defaultName: dataset.fileName,
      filters: CSV_FILTER,
      content: new TextEncoder().encode(csv),
    });
    if (name) saved.push(name);
  }

  return saved.length ? saved.join(" + ") : null;
}

/** Saves every dataset as one sheet of a single Excel workbook. */
export async function saveDatasetsAsExcel(
  datasets: ExportDataset[],
  defaultName: string,
): Promise<string | null> {
  if (datasets.length === 0) return null;

  const XLSX = await import("xlsx");
  const workbook = XLSX.utils.book_new();

  for (const dataset of datasets) {
    const worksheet = XLSX.utils.json_to_sheet(dataset.rows, {
      header: [...dataset.columns],
    });
    XLSX.utils.book_append_sheet(workbook, worksheet, dataset.sheetName);
  }

  const buffer = XLSX.write(workbook, { bookType: "xlsx", type: "array" });

  return saveFileAs({
    defaultName,
    filters: EXCEL_FILTER,
    content: new Uint8Array(buffer),
  });
}
