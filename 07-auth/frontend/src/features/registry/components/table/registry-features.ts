import {
  columnVisibilityFeature,
  rowSelectionFeature,
  tableFeatures,
} from "@tanstack/react-table";
import type { RegistryTableMeta } from "../../types/registry.types";

export const features = tableFeatures({
  rowSelectionFeature,
  columnVisibilityFeature,
  tableMeta: {} as RegistryTableMeta,
});

export type DataTableFeatures = typeof features;
