import { Input } from "@/components/ui/input";
import { getProductByCode } from "@/features/products/api/products.api";
import { FOCUS_CONFIG } from "@/features/registry/config/focus.config";
import type { Registry } from "@/features/registry/types/registry.types";
import type { CellContext } from "@tanstack/react-table";
import useFocusableCell from "../hooks/useFocusableCell";
import type { DataTableFeatures } from "../registry-features";

export default function CodeCell({
  row,
  table,
  getValue,
}: CellContext<DataTableFeatures, Registry, string>) {
  const meta = table.options.meta;
  const value = getValue() ?? "";

  const ref = useFocusableCell({
    rowIndex: row.index,
    column: FOCUS_CONFIG.columns.CODE,
    focus: meta?.focus?.focus ?? null,
  });

  return (
    <Input
      value={value}
      ref={ref}
      onChange={(e) => {
        meta?.updateCell?.(row.index, "code", e.target.value);
      }}
      onKeyDown={async (e) => {
        if (e.key === "Enter") e.preventDefault();

        if (e.key === "Enter" || e.key === "Tab") {
          const inputValue = (e.target as HTMLInputElement).value;

          if (e.key === "Enter" && inputValue === "") {
            const hasValidRows = table
              .getRowModel()
              .rows.some(
                (r) => r.original.product_id !== null && r.index !== row.index,
              );

            if (hasValidRows) {
              // Submit registration
              meta?.submit?.();
              return;
            }

            // If there are no valid rows, do nothing
            return;
          }
          const code = inputValue.trim();
          if (Number.isNaN(Number(code)) || code === "") return;

          try {
            const product = await getProductByCode(code);

            if (!product) return;

            meta?.upsertProduct?.(row.index, product, e.key === "Enter");
          } catch (err) {
            meta?.reportError?.(err);
          }
        }
      }}
    />
  );
}
