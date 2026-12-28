import type { Registry } from "../types/registry.types";
import type { SubmitRegistryResult } from "../types/submit.types";
import { createSale, type CreateSale } from "@/features/sales";

export const buildSaleFromRegistry = (
  rows: Registry[],
  total: number,
): CreateSale | null => {
  // Lines with no units are left out: they are not a sale (and the database
  // itself only accepts quantities greater than 0). Empty amounts ("") are
  // dropped here too.
  const validRows = rows.filter(
    (row) => row.product_id && Number(row.quantity) > 0 && row.price > 0,
  );

  if (validRows.length === 0) return null;

  const items = validRows.map((row) => ({
    product_id: row.product_id!,
    quantity: Number(row.quantity),
    price: row.price,
  }));

  return {
    total,
    items,
  };
};

export interface RegistryProblem {
  rowIndex: number;
  field: "name" | "quantity";
  message: string;
}

/**
 * Every row that must not be sold, with the message the Send dialog shows
 * for it — one per red input: a row whose name no longer matches a product
 * and a bound row without units (or with more units than in stock).
 */
export const collectRegistryProblems = (
  rows: Registry[],
): RegistryProblem[] =>
  rows.flatMap((row, index): RegistryProblem[] => {
    const label = `Row ${index + 1}`;
    const carriesProductData = row.code !== "" || row.price > 0 || row.stock > 0;

    // The name was edited after the product was picked: the row is red and
    // its units would be sold silently under the wrong line otherwise.
    if (row.product_id == null && carriesProductData) {
      return [
        {
          rowIndex: index,
          field: "name" as const,
          message: `${label}: "${row.name}" does not match a product`,
        },
      ];
    }

    if (row.product_id == null) return [];

    if (row.quantity === "") {
      return [
        {
          rowIndex: index,
          field: "quantity" as const,
          message: `${label} (${row.name}): quantity is required`,
        },
      ];
    }

    if (Number(row.quantity) > row.stock) {
      return [
        {
          rowIndex: index,
          field: "quantity" as const,
          message: `Insufficient stock for "${row.name}": requested ${Number(row.quantity)}, available ${row.stock}`,
        },
      ];
    }

    return [];
  });

export const submitRegistrySale = async (
  rows: Registry[],
  total: number,
): Promise<SubmitRegistryResult> => {
  // The offending rows are already flagged in red by their cells: refuse to
  // send anything and report every one of them instead of dropping the line.
  const problems = collectRegistryProblems(rows);
  if (problems.length > 0) {
    return {
      success: false,
      message: problems.map((problem) => problem.message).join("; "),
    };
  }

  const sale = buildSaleFromRegistry(rows, total);

  if (!sale) return { success: false };

  try {
    await createSale(sale);
  } catch (error) {
    // The backend owns the truth: it rejects the sale (409) when the stock
    // is not enough, e.g. it changed on the server after the row was loaded.
    return {
      success: false,
      message:
        error instanceof Error ? error.message : "Failed to create the sale",
    };
  }

  return { success: true };
};
