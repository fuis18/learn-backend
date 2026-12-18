import { useEffect, useId, useRef, useState } from "react";
import { cn } from "cn";

import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { getErrorMessage } from "@/lib/errors";

import { quoteInventory } from "../api/inventory.api";
import type { Quote, QuoteCandidate } from "../types/inventory.types";
import useQuoteTable from "./table/useQuoteTable";
import { quoteCellClass, quoteHeaderClass } from "./table/quote-columns";

/** How long the quantity/unit must stop changing before the quote is
 * requested: typing "1000" fires one request, not four. */
const QUOTE_DEBOUNCE_MS = 400;

/** What the form submits. "custom" (the preselected row, total 0) keeps the
 * typed quantity as-is — the old "Add without supplier" mode; a supplier
 * stores what physically arrives from its offer. */
export type SupplierChoice =
  | { type: "custom" }
  | { type: "supplier"; candidate: QuoteCandidate };

/** Stable identity so resetting the selection never re-renders the parent. */
export const CUSTOM_SUPPLIER: SupplierChoice = { type: "custom" };

interface StockQuoteSectionProps {
  ingredientId: number;
  /** Desired quantity; the quote needs it above 0 to rank suppliers. */
  quantity: number;
  unitId: number;
  onSelectChange: (choice: SupplierChoice) => void;
}

/**
 * The supplier comparison shared by the Add stock dialog: it quotes every
 * offer of the ingredient for the typed quantity and renders them as a
 * radio table with "Custom" (no supplier, total 0) preselected. The quote
 * refetches with a debounce whenever the quantity/unit/ingredient change,
 * and the selection resets with it, so a stale supplier is never submitted.
 * The selection itself lives in the table (row selection feature), which
 * reports the picked offer back through onSelectChange.
 *
 * The min-w-0 on the wrappers is what keeps the table inside the dialog:
 * the form is a grid item of DialogContent and, without it, grows to the
 * table's min-content width and spills past the modal.
 */
const StockQuoteSection = ({
  ingredientId,
  quantity,
  unitId,
  onSelectChange,
}: StockQuoteSectionProps) => {
  const groupId = useId();
  const [quote, setQuote] = useState<Quote | null>(null);
  const [error, setError] = useState<string | null>(null);

  const table = useQuoteTable({
    candidates: quote?.candidates ?? null,
    unit: quote?.unit ?? "",
    groupId,
    resetToken: `${ingredientId}:${quantity}:${unitId}`,
    onSelectionChange: (candidate) =>
      onSelectChange(
        candidate ? { type: "supplier", candidate } : CUSTOM_SUPPLIER,
      ),
  });

  // Monotonic id: a response that arrives after the parameters changed (or
  // after the section unmounted) is dropped instead of rendered.
  const requestIdRef = useRef(0);

  useEffect(() => {
    setQuote(null);
    setError(null);

    if (ingredientId <= 0 || quantity <= 0 || unitId <= 0) return;

    const requestId = ++requestIdRef.current;
    const timer = setTimeout(() => {
      quoteInventory(ingredientId, quantity, unitId)
        .then((result) => {
          if (requestId !== requestIdRef.current) return;
          setQuote(result);
        })
        .catch((err: unknown) => {
          if (requestId !== requestIdRef.current) return;
          setQuote(null);
          setError(getErrorMessage(err, "The quote could not be performed"));
        });
    }, QUOTE_DEBOUNCE_MS);

    return () => {
      clearTimeout(timer);
      requestIdRef.current++;
    };
  }, [ingredientId, quantity, unitId]);

  if (ingredientId <= 0) {
    return (
      <p className="text-sm text-muted-foreground">
        Select an ingredient to compare suppliers.
      </p>
    );
  }
  if (quantity <= 0) {
    return (
      <p className="text-sm text-muted-foreground">
        Enter a quantity above 0 to compare suppliers.
      </p>
    );
  }
  if (unitId <= 0) {
    return (
      <p className="text-sm text-muted-foreground">
        Select a unit to compare suppliers.
      </p>
    );
  }
  if (error) {
    return <p className="text-destructive text-sm">{error}</p>;
  }
  if (!quote) {
    return <p className="text-sm text-muted-foreground">Searching…</p>;
  }

  const rows = table.getRowModel().rows;

  return (
    <div className="min-w-0 space-y-2">
      {quote.candidates.length > 0 ? (
        <p className="text-sm text-muted-foreground">
          Best offer for {quote.needed} {quote.unit} of {quote.ingredientName}.
          Score = total price + leftover value.
        </p>
      ) : (
        <p className="text-sm text-muted-foreground">
          No offer sells this ingredient yet. Add one on the suppliers page
          (admin).
        </p>
      )}

      <div
        className="min-w-0 max-h-56 overflow-auto rounded-md border"
        role="radiogroup"
        aria-label="Supplier"
      >
        <Table>
          <TableHeader>
            {table.getHeaderGroups().map((headerGroup) => (
              <TableRow key={headerGroup.id}>
                {headerGroup.headers.map((header) => (
                  <TableHead
                    key={header.id}
                    className={quoteHeaderClass(header.id)}
                  >
                    {header.isPlaceholder ? null : (
                      <table.FlexRender header={header} />
                    )}
                  </TableHead>
                ))}
              </TableRow>
            ))}
          </TableHeader>
          <TableBody>
            {rows.map((row) => (
              <TableRow
                key={row.id}
                onClick={() => row.toggleSelected(true)}
                className={cn(
                  "cursor-pointer",
                  row.getIsSelected() && "bg-muted/60",
                )}
              >
                {row.getAllCells().map((cell) => (
                  <TableCell
                    key={cell.id}
                    className={quoteCellClass(cell.column.id)}
                  >
                    <table.FlexRender cell={cell} />
                  </TableCell>
                ))}
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </div>
    </div>
  );
};

export default StockQuoteSection;
