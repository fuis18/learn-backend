import { beforeEach, describe, expect, it, vi } from "vitest";
import * as salesApi from "@/features/sales/api/sales.api";
import { EMPTY_REGISTRY_ROW } from "../types/constants";
import type { Registry } from "../types/registry.types";
import {
  buildSaleFromRegistry,
  collectRegistryProblems,
  submitRegistrySale,
} from "./registry.service";

// `registry.service` imports `createSale` through the sales barrel, which
// re-exports this leaf module: mocking the leaf covers the call.
vi.mock("@/features/sales/api/sales.api", () => ({
  listSales: vi.fn(),
  getSaleItems: vi.fn(),
  createSale: vi.fn(),
  exportSales: vi.fn(),
  createSaleReport: vi.fn(),
  getSaleReport: vi.fn(),
  cancelSaleReport: vi.fn(),
  deleteSale: vi.fn(),
}));

const keyboard = { id: 1, code: "1001", name: "Keyboard", price: 10, stock: 5 };
const keycap = { id: 3, code: "1003", name: "Keycap", price: 4, stock: 2 };

const boundRow = (id: number, over: Partial<Registry> = {}): Registry => ({
  ...EMPTY_REGISTRY_ROW,
  id,
  product_id: keyboard.id,
  code: keyboard.code,
  name: keyboard.name,
  quantity: 1,
  price: keyboard.price,
  stock: keyboard.stock,
  total: keyboard.price,
  ...over,
});

const emptyRow = (id: number): Registry => ({ ...EMPTY_REGISTRY_ROW, id });

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(salesApi.createSale).mockResolvedValue({ id: 1 } as never);
});

describe("buildSaleFromRegistry", () => {
  it("maps the rows that carry a product and a positive amount", () => {
    const sale = buildSaleFromRegistry(
      [boundRow(0), emptyRow(1), boundRow(2, { quantity: "" })],
      30,
    );

    expect(sale).toEqual({
      total: 30,
      items: [{ product_id: 1, quantity: 1, price: 10 }],
    });
  });

  it("returns null when no row is sellable", () => {
    // Blank rows and rows without units are not a sale.
    expect(buildSaleFromRegistry([emptyRow(0), boundRow(1, { quantity: "" })], 0)).toBeNull();
    expect(buildSaleFromRegistry([], 0)).toBeNull();
  });
});

describe("collectRegistryProblems", () => {
  it("reports an edited name, a missing amount and an exhausted stock", () => {
    const rows: Registry[] = [
      // Row 1: name edited after the product was picked.
      boundRow(0, { product_id: undefined, name: "Keyboar" }),
      // Row 2: bound but without units.
      boundRow(1, { quantity: "" }),
      // Row 3: more units than in stock.
      boundRow(2, {
        product_id: keycap.id,
        code: keycap.code,
        name: keycap.name,
        quantity: 3,
        price: keycap.price,
        stock: keycap.stock,
        total: 12,
      }),
      // Row 4: a clean line and a blank row are not problems.
      boundRow(3),
      emptyRow(4),
    ];

    const problems = collectRegistryProblems(rows);

    expect(problems).toEqual([
      {
        rowIndex: 0,
        field: "name",
        message: 'Row 1: "Keyboar" does not match a product',
      },
      {
        rowIndex: 1,
        field: "quantity",
        message: "Row 2 (Keyboard): quantity is required",
      },
      {
        rowIndex: 2,
        field: "quantity",
        message: 'Insufficient stock for "Keycap": requested 3, available 2',
      },
    ]);
  });
});

describe("submitRegistrySale", () => {
  it("posts the sale built from the valid rows", async () => {
    const result = await submitRegistrySale([boundRow(0), emptyRow(1)], 10);

    expect(result).toEqual({ success: true });
    expect(salesApi.createSale).toHaveBeenCalledWith({
      total: 10,
      items: [{ product_id: 1, quantity: 1, price: 10 }],
    });
  });

  it("refuses with one message per offending row", async () => {
    const rows: Registry[] = [
      boundRow(0, { product_id: undefined, name: "Keyboar" }),
      boundRow(1, { quantity: "" }),
      boundRow(2, {
        product_id: keycap.id,
        code: keycap.code,
        name: keycap.name,
        quantity: 3,
        price: keycap.price,
        stock: keycap.stock,
        total: 12,
      }),
    ];

    const result = await submitRegistrySale(rows, 0);

    expect(result.success).toBe(false);
    expect(result.message).toBe(
      'Row 1: "Keyboar" does not match a product; ' +
        "Row 2 (Keyboard): quantity is required; " +
        'Insufficient stock for "Keycap": requested 3, available 2',
    );
    expect(salesApi.createSale).not.toHaveBeenCalled();
  });

  it("sends nothing when the registry has no sellable line", async () => {
    const result = await submitRegistrySale([emptyRow(0)], 0);

    expect(result).toEqual({ success: false });
    expect(result.message).toBeUndefined();
    expect(salesApi.createSale).not.toHaveBeenCalled();
  });

  it("surfaces the backend rejection (the stock changed on the server)", async () => {
    vi.mocked(salesApi.createSale).mockRejectedValue(
      new Error("Insufficient stock for \"Keyboard\": requested 6, available 5"),
    );

    const result = await submitRegistrySale([boundRow(0)], 10);

    expect(result).toEqual({
      success: false,
      message:
        'Insufficient stock for "Keyboard": requested 6, available 5',
    });
  });
});
