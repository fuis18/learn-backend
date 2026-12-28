import type { Registry } from "./registry.types";

export const EMPTY_REGISTRY_ROW: Registry = {
  id: 0,
  code: "",
  quantity: "",
  name: "",
  price: 0,
  stock: 0,
  total: 0,
};

/**
 * A row nobody filled in yet: no bound product, no typed text and no
 * leftover product data. Rows that only lost their product (the name was
 * edited) keep the code/price/stock and are therefore *not* empty.
 */
export const isEmptyRegistryRow = (row: Registry): boolean =>
  row.product_id == null &&
  row.name === "" &&
  row.code === "" &&
  row.price === 0;
