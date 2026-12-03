import type React from "react";
import { Checkbox } from "@/components/ui/checkbox";
import type { CellContext, HeaderContext } from "@tanstack/react-table";
import type { Registry } from "@/features/registry/types/registry.types";
import type { DataTableFeatures } from "../registry-features";

let anchorRowIndex: number | null = null;
let shiftHeld = false;

export function CheckHeader({
  table,
}: HeaderContext<DataTableFeatures, Registry, number>) {
  const isAllSelected = table.getIsAllPageRowsSelected();
  const isSomeSelected = table.getIsSomePageRowsSelected();

  return (
    <Checkbox
      checked={isAllSelected || isSomeSelected}
      onCheckedChange={(value) => {
        table.toggleAllPageRowsSelected(!!value);
        anchorRowIndex = null;
      }}
      aria-label="Select all"
    />
  );
}

export function CheckCell({
  row,
  table,
}: CellContext<DataTableFeatures, Registry, number>) {
  const handleClick = (e: React.MouseEvent) => {
    shiftHeld = e.shiftKey;
  };

  const handleCheckedChange = (value: boolean | "indeterminate") => {
    if (shiftHeld && anchorRowIndex !== null && anchorRowIndex !== row.index) {
      const start = Math.min(anchorRowIndex, row.index);
      const end = Math.max(anchorRowIndex, row.index);

      const rows = table.getRowModel().rows;
      for (let i = start; i <= end; i++) {
        const targetRow = rows[i];
        if (targetRow?.getCanSelect()) {
          targetRow.toggleSelected(true);
        }
      }
    } else {
      row.toggleSelected(!!value);
      anchorRowIndex = row.index;
    }

    shiftHeld = false;
  };

  return (
    <Checkbox
      disabled={!row.getCanSelect()}
      checked={row.getIsSelected()}
      onClick={handleClick}
      onCheckedChange={handleCheckedChange}
      aria-label="Select row"
    />
  );
}
