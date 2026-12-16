import { beforeEach, describe, expect, it, vi } from "vitest";
import { saveFileAs } from "@/lib/saveFile";
import type { Unit } from "@/features/units";
import type { Inventory } from "@/features/inventory";
import type { Supplier } from "../types/suppliers.types";
import { exportSuppliersCsv, exportSuppliersExcel } from "./exportSuppliers";
import * as suppliersApi from "../api/suppliers.api";
import * as inventoryApi from "@/features/inventory";

vi.mock("@/lib/saveFile", () => ({
  saveFileAs: vi.fn(
    (options: { defaultName: string }) => Promise.resolve(options.defaultName),
  ),
}));

vi.mock("../api/suppliers.api", () => ({
  listSuppliers: vi.fn(),
}));

vi.mock("@/features/inventory", () => ({
  listInventory: vi.fn(),
}));

const kilogram: Unit = {
  id: 3,
  name: "Kilogram",
  abbreviation: "kg",
  baseMultiplier: 1000,
  unitType: "MASS",
  isPrimary: false,
};

const molino: Supplier = {
  id: 9,
  name: "Molino Andino",
  contact_email: "ventas@molino.test",
  phone: "555-0101",
  created_at: "2026-01-01T00:00:00Z",
};

const offer: Inventory = {
  id: 50,
  name: "Rice — 5 kg",
  price: 7.5,
  ingredientId: 1,
  ingredient: { id: 1, name: "Rice" },
  supplierId: molino.id,
  supplier: { id: molino.id, name: molino.name },
  packageQuantity: 5,
  unitId: kilogram.id,
  unit: kilogram,
};

const savedFiles = () =>
  vi.mocked(saveFileAs).mock.calls.map(([options]) => options);

const text = (content: Uint8Array) => new TextDecoder().decode(content);

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(suppliersApi.listSuppliers).mockResolvedValue([molino]);
  vi.mocked(inventoryApi.listInventory).mockResolvedValue([offer]);
});

describe("exportSuppliers", () => {
  it("downloads the catalog and the offers as two CSV files", async () => {
    const name = await exportSuppliersCsv();

    // Both files the import dialog takes, named like the fixtures.
    expect(name).toBe("suppliers.csv + inventory.csv");
    expect(savedFiles().map((file) => file.defaultName)).toEqual([
      "suppliers.csv",
      "inventory.csv",
    ]);

    const [suppliersCsv, offersCsv] = savedFiles().map((file) =>
      text(file.content),
    );

    // The supplier columns are the ones the import validates.
    expect(suppliersCsv.split(/\r?\n/)[0]).toBe("name,contact_email,phone");
    expect(suppliersCsv).toContain("Molino Andino,ventas@molino.test,555-0101");

    // The offer columns are the ones the import resolves: the supplier and
    // ingredient by name, the package and the price as numbers, the unit
    // by abbreviation. price_per_primary_unit is the derived column of the
    // fixture: 7.5 / (5 kg * 1000) = 0.0015 per gram.
    expect(offersCsv.split(/\r?\n/)[0]).toBe(
      "id,supplier,ingredient,unit_type,package_quantity,unit,price,price_per_primary_unit",
    );
    expect(offersCsv).toContain("50,Molino Andino,Rice,MASS,5,kg,7.5,0.0015");
  });

  it("downloads the same pair as two single-sheet Excel workbooks", async () => {
    const name = await exportSuppliersExcel();

    expect(name).toBe("suppliers.xlsx + inventory.xlsx");
    expect(savedFiles().map((file) => file.defaultName)).toEqual([
      "suppliers.xlsx",
      "inventory.xlsx",
    ]);

    // Each import input reads the first sheet of its file, so every
    // workbook carries exactly one sheet instead of both in one book.
    const XLSX = await import("xlsx");
    const books = savedFiles().map((file) =>
      XLSX.read(new Uint8Array(file.content), { type: "array" }),
    );

    expect(books[0].SheetNames).toEqual(["Suppliers"]);
    expect(books[1].SheetNames).toEqual(["Inventory"]);

    const offerSheet = XLSX.utils.sheet_to_json<Record<string, unknown>>(
      books[1].Sheets["Inventory"],
    );
    expect(offerSheet[0]).toMatchObject({
      supplier: "Molino Andino",
      ingredient: "Rice",
      package_quantity: 5,
      unit: "kg",
      price: 7.5,
    });
  });
});
