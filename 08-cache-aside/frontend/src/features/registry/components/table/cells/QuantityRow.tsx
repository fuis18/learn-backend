import { Input } from "@/components/ui/input";
import { cn } from "cn";
import { FOCUS_CONFIG } from "@/features/registry/config/focus.config";
import { isEmptyRegistryRow } from "@/features/registry/types/constants";
import type { Registry } from "@/features/registry/types/registry.types";
import type { CellContext } from "@tanstack/react-table";
import { useRef, useState } from "react";
import useFocusableCell from "../hooks/useFocusableCell";
import type { DataTableFeatures } from "../registry-features";

/**
 * Quantity cell: the amount input plus the available stock next to it,
 * rendered as "{amount} / {total}" (e.g. "2 / 10").
 *
 * - The cell participates in the focus system: after accepting a product
 *   with Tab (NameRow) the focus lands here with the amount ("1") fully
 *   selected, ready to be typed over. A mouse click places the cursor
 *   instead (no forced selection).
 * - The arrow keys step the amount by one, never below 0: an amount of 0
 *   stays empty ("", never "0").
 * - Enter runs the stock verification, painting the input border in red
 *   when the amount is empty or exceeds the stock, and then either focuses
 *   the empty row below or creates the next one (only when none exists).
 */
export default function QuantityCell({
  row,
  table,
  getValue,
}: CellContext<DataTableFeatures, Registry, number | "">) {
  const meta = table.options.meta;
  const value = getValue();
  const stock = row.original.stock;
  // The indicator only makes sense once a product was picked for the row.
  const hasProduct = row.original.product_id != null;
  // An empty amount (never typed over) or beyond the available stock:
  // rejected on Enter (and on Send, and server-side).
  const invalid = hasProduct && (value === "" || Number(value) > stock);
  // The red border is revealed on Enter, not while typing; the Send button
  // re-checks every row through `submitTick`.
  const [verified, setVerified] = useState(false);
  const showInvalid = invalid && (verified || (meta?.submitTick ?? 0) > 0);

  // A mousedown-driven focus must keep the browser's own cursor placement:
  // only keyboard/programmatic focus selects the whole amount.
  const clickedRef = useRef(false);

  const ref = useFocusableCell({
    rowIndex: row.index,
    column: FOCUS_CONFIG.columns.QUANTITY,
    focus: meta?.focus?.focus ?? null,
  });

  return (
    <div className="flex items-center gap-2">
      <Input
        ref={ref}
        type="number"
        value={value}
        min="0"
        aria-invalid={showInvalid ? true : undefined}
        className="min-w-0 flex-1"
        onMouseDown={() => {
          clickedRef.current = true;
        }}
        onBlur={() => {
          clickedRef.current = false;
        }}
        onFocus={(e) => {
          if (clickedRef.current) {
            clickedRef.current = false;
            return;
          }
          e.target.select();
        }}
        onChange={(e) => {
          setVerified(false);
          // Deleting the amount (or lowering it to 0) keeps the cell empty
          // instead of snapping it back to 0.
          const raw = e.target.value;
          const next = raw === "" || Number(raw) <= 0 ? "" : Number(raw);
          meta?.updateCell?.(row.index, "quantity", next);
        }}
        onKeyDown={(e) => {
          // jsdom (and the "never below 0" rule) has no native spinner to
          // rely on: step the amount by hand.
          if (e.key === "ArrowUp" || e.key === "ArrowDown") {
            e.preventDefault();
            setVerified(false);
            const current = value === "" ? 0 : Number(value);
            const next =
              e.key === "ArrowUp" ? current + 1 : Math.max(0, current - 1);
            meta?.updateCell?.(row.index, "quantity", next <= 0 ? "" : next);
            return;
          }

          if (e.key !== "Enter") return;
          e.preventDefault();

          // The verification happens now: only the input border turns red
          // when the amount is empty or exceeds the stock. The sale itself
          // is still rejected on submit (client and backend).
          setVerified(true);

          const rows = table.getRowModel().rows;

          // The empty row below (the last one) is reused: Enter never piles
          // up empty rows. When none exists, the next one is created.
          const emptyIndex = rows.reduce(
            (found, r, i) =>
              i >= row.index && isEmptyRegistryRow(r.original) ? i : found,
            -1,
          );

          if (emptyIndex !== -1) {
            meta?.focus?.focusCell(emptyIndex);
            return;
          }

          meta?.addRow?.();
        }}
      />
      {hasProduct && (
        <span
          className={cn(
            "whitespace-nowrap text-sm tabular-nums text-muted-foreground",
          )}
        >
          {Number(value)} / {stock}
        </span>
      )}
    </div>
  );
}
