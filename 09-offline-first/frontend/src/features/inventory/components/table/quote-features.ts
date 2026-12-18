import { rowSelectionFeature, tableFeatures } from "@tanstack/react-table";

/** The supplier comparison is a radio list: which offer (or the "Custom"
 *  row) is picked lives in the row selection feature. */
export const features = tableFeatures({ rowSelectionFeature });

export type QuoteFeatures = typeof features;
