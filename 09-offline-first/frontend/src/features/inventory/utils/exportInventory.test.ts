import { beforeEach, describe, expect, it, vi } from "vitest";
import { saveFileAs } from "@/lib/saveFile";
import type { Unit } from "@/features/units";
import type { Inventory } from "../types/inventory.types";
import { exportInventoryCsv, exportInventoryExcel } from "./exportInventory";
import * as inventoryApi from "../api/inventory.api";

vi.mock("@/lib/saveFile", () => ({
  saveFileAs: vi.fn(
    (options: { defaultName: string }) => Promise.resolve(options.defaultName),
  ),
}));

vi.mock("../api/inventory.api", () => ({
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

const offer: Inventory = {
  id: 50,
  name: "Rice — 5 kg",
  price: 7.5,
  ingredientId: 1,
  ingredient: { id: 1, name: "Rice" },
  supplierId: 9,
  supplier: { id: 9, name: "Molino Andino" },
  packageQuantity: 5,
  unitId: kilogram.id,
  unit: kilogram,
};

const savedFiles = () =>
  vi.mocked(saveFileAs).mock.calls.map(([options]) => options);

const text = (content: Uint8Array) => new TextDecoder().decode(content);

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(inventoryApi.listInventory).mockResolvedValue([offer]);
});

describe("exportInventory", () => {
  it("downloads the offers as a CSV file", async () => {
    const name = await exportInventoryCsv();

    expect(name).toBe("inventory.csv");
    expect(savedFiles().map((file) => file.defaultName)).toEqual([
      "inventory.csv",
    ]);

    const offersCsv = text(savedFiles()[0].content);

    // The offer columns are the ones the import resolves: the supplier and
    // ingredient by name, the package and the price as numbers, the unit
    // by abbreviation. price_per_primary_unit is the derived column of the
    // fixture: 7.5 / (5 kg * 1000) = 0.0015 per gram.
    expect(offersCsv.split(/\r?\n/)[0]).toBe(
      "id,supplier,ingredient,unit_type,package_quantity,unit,price,price_per_primary_unit",
    );
    expect(offersCsv).toContain("50,Molino Andino,Rice,MASS,5,kg,7.5,0.0015");
  });

  it("downloads the same offers as a single-sheet Excel workbook", async () => {
    const name = await exportInventoryExcel();

    expect(name).toBe("inventory.xlsx");
    expect(savedFiles().map((file) => file.defaultName)).toEqual([
      "inventory.xlsx",
    ]);

    const XLSX = await import("xlsx");
    const book = XLSX.read(new Uint8Array(savedFiles()[0].content), {
      type: "array",
    });

    expect(book.SheetNames).toEqual(["Inventory"]);

    const sheet = XLSX.utils.sheet_to_json<Record<string, unknown>>(
      book.Sheets["Inventory"],
    );
    expect(sheet[0]).toMatchObject({
      supplier: "Molino Andino",
      ingredient: "Rice",
      package_quantity: 5,
      unit: "kg",
      price: 7.5,
    });
  });
});
