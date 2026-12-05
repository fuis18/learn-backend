import {
  createPaginatedRowModel,
  rowPaginationFeature,
  tableFeatures,
} from "@tanstack/react-table";

// The offers table has no header (it renders inside the supplier
// accordion panel), so only pagination is needed: no sorting, no
// column visibility.
export const features = tableFeatures({
  rowPaginationFeature,
  paginatedRowModel: createPaginatedRowModel(),
});

export type PresentationsFeatures = typeof features;
