import type { RegistryFocus } from "../hooks/useRegistryFocus";

/** Shape of `options.meta` for the registry table (see `table/registry-features.ts`). */
export interface RegistryTableMeta {
  updateCell?: <K extends keyof Registry>(
    rowIndex: number,
    columnId: K,
    value: Registry[K],
  ) => void;
  updateRow?: (rowIndex: number, data: Partial<Registry>) => void;
  addRow?: () => void;
  focus?: RegistryFocus | null;
  upsertProduct?: (
    rowIndex: number,
    product: {
      id: number;
      code: number | string;
      name: string;
      price: number;
    },
    createRow: boolean,
  ) => void;
  submit?: () => void;
  /** Reports a lookup failure (e.g. the API is unreachable) to the page. */
  reportError?: (error: unknown) => void;
}

export interface RegistryTableProps {
  data: Registry[];
  meta?: RegistryTableMeta;
  onSelectionChange?: (rows: Registry[]) => void;
}

export interface Registry {
  id: number;
  product_id?: number;
  code: string;
  quantity: number;
  name: string;
  price: number;
  total: number;
}
