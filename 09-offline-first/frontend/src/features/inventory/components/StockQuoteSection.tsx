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
import { CURRENCY_FORMATTERS } from "@/config";
import { getErrorMessage } from "@/lib/errors";

import { quoteInventory } from "../api/inventory.api";
import type { Quote, QuoteCandidate } from "../types/inventory.types";

const priceFormatter = CURRENCY_FORMATTERS.USD;

/** How long the quantity/unit must stop changing before the quote is
 * requested: typing "1000" fires one request, not four. */
const QUOTE_DEBOUNCE_MS = 400;

/** What the form submits. "custom" (the preselected row, total 0) keeps the
 * typed quantity as-is — the old "Add without supplier" mode; a supplier
 * stores what physically arrives from its presentation. */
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
 * The supplier comparison shared by the create dialog and + Stock: it
 * quotes every presentation of the ingredient for the typed quantity and
 * renders them as a radio table with "Custom" (no supplier, total 0)
 * preselected. The quote refetches with a debounce whenever the
 * quantity/unit/ingredient change, and the selection falls back to
 * "custom" with it, so a stale supplier is never submitted.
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
  const [selectedId, setSelectedId] = useState<number | null>(null);

  // The callback belongs to the parent's latest render; keeping it in a
  // ref leaves the fetch effect dependent only on the quote parameters.
  const onSelectChangeRef = useRef(onSelectChange);
  onSelectChangeRef.current = onSelectChange;

  // Monotonic id: a response that arrives after the parameters changed (or
  // after the section unmounted) is dropped instead of rendered.
  const requestIdRef = useRef(0);

  useEffect(() => {
    setSelectedId(null);
    onSelectChangeRef.current(CUSTOM_SUPPLIER);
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

  const selectCustom = () => {
    setSelectedId(null);
    onSelectChangeRef.current(CUSTOM_SUPPLIER);
  };

  const selectSupplier = (candidate: QuoteCandidate) => {
    setSelectedId(candidate.id);
    onSelectChangeRef.current({ type: "supplier", candidate });
  };

  return (
    <div className="min-w-0 space-y-2">
      {quote.candidates.length > 0 ? (
        <p className="text-sm text-muted-foreground">
          Best offer for {quote.needed} {quote.unit} of {quote.ingredientName}.
          Score = total price + leftover value.
        </p>
      ) : (
        <p className="text-sm text-muted-foreground">
          No presentation sells this ingredient yet. Add one on the suppliers
          page (admin).
        </p>
      )}

      <div
        className="min-w-0 max-h-56 overflow-auto rounded-md border"
        role="radiogroup"
        aria-label="Supplier"
      >
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Supplier</TableHead>
              <TableHead>Package</TableHead>
              <TableHead className="text-right">Amount</TableHead>
              <TableHead className="text-right">Total</TableHead>
              <TableHead className="text-right">Leftover</TableHead>
              <TableHead className="text-right">Score</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            <TableRow
              onClick={selectCustom}
              className={cn(
                "cursor-pointer",
                selectedId === null && "bg-muted/60",
              )}
            >
              <TableCell className="font-medium">
                <label className="flex cursor-pointer items-center gap-2">
                  <input
                    type="radio"
                    name={groupId}
                    checked={selectedId === null}
                    onChange={selectCustom}
                    className="accent-primary"
                  />
                  Custom
                </label>
              </TableCell>
              <TableCell>—</TableCell>
              <TableCell className="text-right">—</TableCell>
              <TableCell className="text-right">
                {priceFormatter.format(0)}
              </TableCell>
              <TableCell className="text-right">—</TableCell>
              <TableCell className="text-right">—</TableCell>
            </TableRow>

            {quote.candidates.map((candidate) => (
              <TableRow
                key={candidate.id}
                onClick={() => selectSupplier(candidate)}
                className={cn(
                  "cursor-pointer",
                  selectedId === candidate.id && "bg-muted/60",
                )}
              >
                <TableCell className="font-medium">
                  <label className="flex cursor-pointer items-center gap-2">
                    <input
                      type="radio"
                      name={groupId}
                      checked={selectedId === candidate.id}
                      onChange={() => selectSupplier(candidate)}
                      className="accent-primary"
                    />
                    {candidate.supplier.name}
                  </label>
                  {candidate.best && (
                    <span className="ml-1 text-xs text-success">★ best</span>
                  )}
                </TableCell>
                <TableCell>
                  {candidate.packageQuantity} {candidate.unit} ×{" "}
                  {candidate.packages}
                </TableCell>
                <TableCell className="text-right">
                  {candidate.amount} {quote.unit}
                </TableCell>
                <TableCell className="text-right">
                  {priceFormatter.format(candidate.total)}
                </TableCell>
                <TableCell className="text-right">
                  {candidate.leftover > 0
                    ? `${candidate.leftover} ${quote.unit}`
                    : "—"}
                </TableCell>
                <TableCell className="text-right">
                  {priceFormatter.format(candidate.score)}
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </div>
    </div>
  );
};

export default StockQuoteSection;
