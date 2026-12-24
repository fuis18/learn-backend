import { renderHook } from "@testing-library/react";
import type { Dispatch, SetStateAction } from "react";
import { describe, expect, it, vi } from "vitest";
import { EMPTY_REGISTRY_ROW } from "../types/constants";
import type { Registry } from "../types/registry.types";
import type { RegistryFocus } from "./useRegistryFocus";
import { useRegistryActions } from "./useRegistryActions";

const keyboard = { id: 1, code: "1001", name: "Keyboard", price: 10, stock: 5 };
const keycap = { id: 3, code: "1003", name: "Keycap", price: 4, stock: 2 };

const boundRow = (id: number, over: Partial<Registry> = {}): Registry => ({
  ...EMPTY_REGISTRY_ROW,
  id,
  product_id: 1,
  code: "1001",
  name: "Keyboard",
  quantity: 1,
  price: 10,
  stock: 5,
  total: 10,
  ...over,
});

const emptyRow = (id: number): Registry => ({ ...EMPTY_REGISTRY_ROW, id });

/**
 * The hook drives plain state through `setData`: run its updater against a
 * captured array instead of a React state so every case is a pure
 * before/after comparison. `focus` is a stub to record where the table
 * would move the cursor.
 */
const setup = (initial: Registry[]) => {
  let state = initial;
  const setData = vi.fn<Dispatch<SetStateAction<Registry[]>>>((updater) => {
    state = typeof updater === "function" ? updater(state) : updater;
  });
  const focus = {
    focus: null,
    preference: "name",
    setPreference: vi.fn(),
    focusCell: vi.fn(),
    focusFirstRow: vi.fn(),
    clearFocus: vi.fn(),
  } satisfies RegistryFocus;

  const { result } = renderHook(() => useRegistryActions(setData, focus));

  return {
    actions: result.current,
    focus,
    get state() {
      return state;
    },
  };
};

describe("upsertProduct", () => {
  it("adds a unit to the row that already holds the product (name path)", () => {
    const store = setup([boundRow(0), emptyRow(1)]);

    // The product lives in row 1: picking it again from the empty row 2
    // bumps the existing line instead of creating another one.
    store.actions.upsertProduct(1, keyboard, true);

    expect(store.state).toHaveLength(2);
    expect(store.state[0].quantity).toBe(2);
    expect(store.state[0].total).toBe(20);
    // The row that asked for the product stays empty…
    expect(store.state[1]).toEqual(emptyRow(1));
    // …and the focus never moves on a duplicate.
    expect(store.focus.focusCell).not.toHaveBeenCalled();
  });

  it("clears the current row when the same code points to a product held elsewhere", () => {
    const store = setup([
      boundRow(0),
      boundRow(1, {
        product_id: 3,
        code: "1003",
        name: "Keycap",
        price: 4,
        stock: 2,
        total: 4,
      }),
    ]);

    // CodeRow types "1001" in a row that already sells the Keycap.
    store.actions.upsertProduct(1, keyboard, true);

    expect(store.state).toHaveLength(2);
    expect(store.state[0].quantity).toBe(2);
    // The current row is emptied (it is not part of the sale anymore)…
    expect(store.state[1]).toEqual(emptyRow(1));
    // …without appending a row or touching the focus.
    expect(store.focus.focusCell).not.toHaveBeenCalled();
  });

  it("bumps the quantity in place when the row already holds the product", () => {
    const store = setup([boundRow(0), emptyRow(1)]);

    // The dropdown item with the check mark: same product, same row.
    store.actions.upsertProduct(0, keyboard, true);

    expect(store.state).toHaveLength(2);
    expect(store.state[0].quantity).toBe(2);
    expect(store.state[0].total).toBe(20);
    expect(store.focus.focusCell).not.toHaveBeenCalled();
  });

  it("focuses the empty row behind instead of appending a second one", () => {
    // A row whose name lost its product (edited) but keeps the product data.
    const edited = { ...boundRow(0), product_id: undefined, name: "Keyboar" };
    const store = setup([edited, emptyRow(1)]);

    // Accepting the product again used to append a third row every time.
    store.actions.upsertProduct(0, keyboard, true);

    expect(store.state).toHaveLength(2);
    expect(store.state[0].product_id).toBe(1);
    expect(store.state[0].name).toBe("Keyboard");
    expect(store.state[1]).toEqual(emptyRow(1));
    expect(store.focus.focusCell).toHaveBeenCalledWith(1);
  });

  it("appends the next row when no empty one exists", () => {
    const store = setup([boundRow(0)]);

    store.actions.upsertProduct(0, keycap, true);

    expect(store.state).toHaveLength(2);
    expect(store.state[0].product_id).toBe(3);
    expect(store.state[1]).toEqual(emptyRow(1));
    expect(store.focus.focusCell).toHaveBeenCalledWith(1);
  });

  it("never appends when the product is accepted with Tab (createRow=false)", () => {
    const store = setup([emptyRow(0)]);

    store.actions.upsertProduct(0, keyboard, false);

    expect(store.state).toHaveLength(1);
    expect(store.state[0].product_id).toBe(1);
    expect(store.state[0].quantity).toBe(1);
    expect(store.focus.focusCell).not.toHaveBeenCalled();
  });
});
