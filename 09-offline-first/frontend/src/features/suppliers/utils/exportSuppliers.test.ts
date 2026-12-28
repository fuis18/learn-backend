import { beforeEach, describe, expect, it, vi } from "vitest";
import { saveFileAs } from "@/lib/saveFile";
import type { Supplier } from "../types/suppliers.types";
import { exportSuppliersCsv, exportSuppliersExcel } from "./exportSuppliers";
import * as suppliersApi from "../api/suppliers.api";

vi.mock("@/lib/saveFile", () => ({
  saveFileAs: vi.fn(
    (options: { defaultName: string }) => Promise.resolve(options.defaultName),
  ),
}));

vi.mock("../api/suppliers.api", () => ({
  listSuppliers: vi.fn(),
}));

const molino: Supplier = {
  id: 9,
  name: "Molino Andino",
  contact_email: "ventas@molino.test",
  phone: "555-0101",
};

const savedFiles = () =>
  vi.mocked(saveFileAs).mock.calls.map(([options]) => options);

const text = (content: Uint8Array) => new TextDecoder().decode(content);

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(suppliersApi.listSuppliers).mockResolvedValue([molino]);
});

describe("exportSuppliers", () => {
  it("downloads the catalog as a CSV file", async () => {
    const name = await exportSuppliersCsv();

    expect(name).toBe("suppliers.csv");
    expect(savedFiles().map((file) => file.defaultName)).toEqual([
      "suppliers.csv",
    ]);

    const suppliersCsv = text(savedFiles()[0].content);

    // The supplier columns are the ones the import validates.
    expect(suppliersCsv.split(/\r?\n/)[0]).toBe("name,contact_email,phone");
    expect(suppliersCsv).toContain("Molino Andino,ventas@molino.test,555-0101");
  });

  it("downloads the same catalog as a single-sheet Excel workbook", async () => {
    const name = await exportSuppliersExcel();

    expect(name).toBe("suppliers.xlsx");
    expect(savedFiles().map((file) => file.defaultName)).toEqual([
      "suppliers.xlsx",
    ]);

    const XLSX = await import("xlsx");
    const book = XLSX.read(new Uint8Array(savedFiles()[0].content), {
      type: "array",
    });

    expect(book.SheetNames).toEqual(["Suppliers"]);

    const sheet = XLSX.utils.sheet_to_json<Record<string, unknown>>(
      book.Sheets["Suppliers"],
    );
    expect(sheet[0]).toMatchObject({
      name: "Molino Andino",
      contact_email: "ventas@molino.test",
      phone: "555-0101",
    });
  });
});
