import { tableFeatures } from "@tanstack/react-table";

/** The sale-details dialog renders a fixed, read-only list of lines: no
 *  sorting, no pagination and no selection, so it only needs the core
 *  slots every table uses to render headers and cells. */
export const features = tableFeatures({});

export type SaleDialogFeatures = typeof features;
