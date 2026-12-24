import { EMPTY_REGISTRY_ROW, isEmptyRegistryRow } from "../types/constants";
import type { Registry } from "../types/registry.types";
import type { RegistryFocus } from "./useRegistryFocus";

export const useRegistryActions = (
  setData: React.Dispatch<React.SetStateAction<Registry[]>>,
  focus: RegistryFocus,
) => {
  const addRow = () => {
    setData((prev) => {
      const nextIndex = prev.length;
      focus.focusCell(nextIndex);
      return [...prev, { ...EMPTY_REGISTRY_ROW, id: nextIndex }];
    });
  };

  const deleteRows = (rows: Registry[]) => {
    setData((prev) => {
      const ids = new Set(rows.map((r) => r.id));

      const filtered = prev.filter((row) => !ids.has(row.id));

      const result = filtered.length === 0 ? [EMPTY_REGISTRY_ROW] : filtered;

      return result.map((row, i) => ({ ...row, id: i }));
    });
  };

  const calculateTotal = (row: Registry) => ({
    ...row,
    // "" (empty amount) counts as 0 for the row total.
    total: Number(row.quantity) * row.price,
  });

  const updateCell = <K extends keyof Registry>(
    rowIndex: number,
    columnId: K,
    value: Registry[K],
  ) => {
    setData((prev) =>
      prev.map((row, i) => {
        if (i !== rowIndex) return row;

        const updatedRow = {
          ...row,
          [columnId]: value,
        };

        return calculateTotal(updatedRow);
      }),
    );
  };

  const updateRow = (rowIndex: number, newData: Partial<Registry>) => {
    setData((prev) =>
      prev.map((row, i) => (i === rowIndex ? { ...row, ...newData } : row)),
    );
  };

  const upsertProduct = (
    rowIndex: number,
    product: {
      id: number;
      code: number | string;
      name: string;
      price: number;
      stock: number;
    },
    createRow: boolean,
  ) => {
    setData((prev) => {
      const existingIndex = prev.findIndex(
        (r, i) => i !== rowIndex && r.product_id === product.id,
      );

      // ALREADY EXISTS → add quantity and clear current row
      if (existingIndex !== -1) {
        return prev.map((row, i) => {
          // increase existing row
          if (i === existingIndex) {
            const quantity = Number(row.quantity) + 1;
            return {
              ...row,
              quantity,
              total: quantity * row.price,
            };
          }

          // clear current row
          if (i === rowIndex) {
            return {
              ...EMPTY_REGISTRY_ROW,
              id: row.id,
            };
          }

          return row;
        });
      }

      // SAME ROW → this row already holds the clicked product (the dropdown
      // item with the check mark): add one more unit instead of selecting it
      // again, which used to reset the quantity to 1 and append another
      // empty row.
      if (prev[rowIndex]?.product_id === product.id) {
        return prev.map((row, i) => {
          if (i !== rowIndex) return row;

          const quantity = Number(row.quantity) + 1;
          return { ...row, quantity, total: quantity * row.price };
        });
      }

      // DOES NOT EXIST → use current row
      const updated = prev.map((row, i) =>
        i === rowIndex
          ? {
              ...row,
              product_id: product.id,
              code: String(product.code),
              name: product.name,
              price: product.price,
              stock: product.stock,
              quantity: 1,
              total: product.price,
            }
          : row,
      );

      // ONLY HERE is a new row created — but only when no empty row sits
      // after this one already. Re-picking a product (e.g. after deleting
      // letters of its name) used to append a fresh empty row every time
      // and left the table full of them: focus the empty row instead.
      if (createRow) {
        const emptyIndex = updated.reduce(
          (found, row, i) => (i > rowIndex && isEmptyRegistryRow(row) ? i : found),
          -1,
        );

        if (emptyIndex !== -1) {
          focus.focusCell(emptyIndex);
          return updated;
        }

        const nextIndex = updated.length;
        focus.focusCell(nextIndex);

        return [...updated, { ...EMPTY_REGISTRY_ROW, id: nextIndex }];
      }

      return updated;
    });
  };

  return {
    addRow,
    deleteRows,
    updateCell,
    updateRow,
    upsertProduct,
  };
};
