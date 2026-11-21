import type { Registry } from "../types/registry.types";
import { createSale, type CreateSale } from "@/features/sales";

export const buildSaleFromRegistry = (
  rows: Registry[],
  total: number,
): CreateSale | null => {
  const validRows = rows.filter(
    (row) => row.product_id && row.quantity >= 0 && row.price > 0,
  );

  if (validRows.length === 0) return null;

  const items = validRows.map((row) => ({
    product_id: row.product_id!,
    quantity: row.quantity,
    price: row.price,
  }));

  return {
    total,
    items,
  };
};

export const submitRegistrySale = async (
  rows: Registry[],
  total: number,
): Promise<boolean> => {
  const sale = buildSaleFromRegistry(rows, total);

  if (!sale) return false;

  await createSale(sale);

  return true;
};
