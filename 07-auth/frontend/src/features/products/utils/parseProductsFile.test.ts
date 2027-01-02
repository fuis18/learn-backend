import { describe, expect, it } from "vitest";
import { parseProductsFile } from "./parseProductsFile";
import { buildImportItems } from "./importItems";

/** The rows an export writes: numbers stay numbers, ids come along too. */
const API_ROWS = [
  { id: 1, code: "10", name: "Empanada", price: 0.86, stock: 88 },
  { id: 2, code: "20", name: "Ceviche", price: 5.14, stock: 63 },
  // An optional stock column: an existing product keeps its stock.
  { id: 3, code: "30", name: "Chicken Soup", price: 2.86, stock: null },
];

const COLUMNS = ["id", "code", "name", "price", "stock"] as const;

async function buildWorkbook(bookType: "xlsx" | "ods"): Promise<File> {
  const XLSX = await import("xlsx");
  const workbook = XLSX.utils.book_new();
  const sheet = XLSX.utils.json_to_sheet(API_ROWS, { header: [...COLUMNS] });
  XLSX.utils.book_append_sheet(workbook, sheet, "Products");

  const buffer = XLSX.write(workbook, { bookType, type: "array" });
  const name = bookType === "ods" ? "products.ods" : "products.xlsx";
  return new File([new Uint8Array(buffer)], name);
}

async function buildCsv(): Promise<File> {
  const { default: Papa } = await import("papaparse");
  const csv = Papa.unparse(API_ROWS, { columns: [...COLUMNS] });
  return new File([csv], "products.csv");
}

const EXPECTED = [
  { code: "10", name: "Empanada", price: 0.86, stock: 88 },
  { code: "20", name: "Ceviche", price: 5.14, stock: 63 },
  { code: "30", name: "Chicken Soup", price: 2.86, stock: null },
];

describe("parseProductsFile", () => {
  it.each(["csv", "xlsx", "ods"] as const)(
    "returns every cell of a %s file as a string",
    async (format) => {
      const file =
        format === "csv"
          ? await buildCsv()
          : await buildWorkbook(format === "ods" ? "ods" : "xlsx");

      const rows = await parseProductsFile(file);

      expect(rows).toHaveLength(API_ROWS.length);
      for (const row of rows) {
        for (const value of Object.values(row)) {
          expect(typeof value).toBe("string");
        }
      }
    },
  );

  it.each(["csv", "xlsx", "ods"] as const)(
    "builds the same import payload from a %s file",
    async (format) => {
      const file =
        format === "csv"
          ? await buildCsv()
          : await buildWorkbook(format === "ods" ? "ods" : "xlsx");

      const items = buildImportItems(await parseProductsFile(file));

      expect(items).toEqual(EXPECTED);
    },
  );

  it("keeps a missing stock as null instead of 0", async () => {
    const items = buildImportItems(
      await parseProductsFile(await buildWorkbook("ods")),
    );

    expect(items[2].stock).toBeNull();
  });

  it("rejects an unsupported extension", async () => {
    await expect(parseProductsFile(new File([""], "products.txt"))).rejects.toThrow(
      "Unsupported format: .txt",
    );
  });
});
