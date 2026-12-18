import { useEffect, useMemo, useRef, useState } from "react";
import { useTable, type RowSelectionState } from "@tanstack/react-table";
import type { QuoteCandidate } from "../../types/inventory.types";
import {
  CUSTOM_ROW_ID,
  getQuoteColumns,
  type QuoteRow,
} from "./quote-columns";
import { features } from "./quote-features";

interface UseQuoteTableParams {
  /** Offers to compare, or null while the quote has not arrived: the
   *  preselected "Custom" row is always there. */
  candidates: QuoteCandidate[] | null;
  /** Unit the amounts are expressed in; it arrives with the quote. */
  unit: string;
  /** Shared radio-group name of the comparison. */
  groupId: string;
  /** Quantity/unit/ingredient tuple: changing it drops a selection quoted
   *  for other parameters. */
  resetToken: string;
  /** Called when the picked row changes; null means the "Custom" row. */
  onSelectionChange: (candidate: QuoteCandidate | null) => void;
}

/** The supplier comparison table: the "Custom" row plus every offer of the
 *  quote, holding a single radio-style selection in the row selection
 *  feature. The selection resets whenever the quote parameters change (or
 *  the picked offer leaves the quote), so a stale supplier is never
 *  reported as picked. */
const useQuoteTable = ({
  candidates,
  unit,
  groupId,
  resetToken,
  onSelectionChange,
}: UseQuoteTableParams) => {
  const [rowSelection, setRowSelection] = useState<RowSelectionState>({
    [CUSTOM_ROW_ID]: true,
  });

  const rows = useMemo<QuoteRow[]>(
    () => [
      { id: CUSTOM_ROW_ID, candidate: null },
      ...(candidates ?? []).map((candidate) => ({
        id: String(candidate.id),
        candidate,
      })),
    ],
    [candidates],
  );

  const columns = useMemo(
    () => getQuoteColumns({ unit, groupId }),
    [unit, groupId],
  );

  // The callback belongs to the parent's latest render; keeping it in a ref
  // leaves the selection effects dependent only on the selection itself.
  const onSelectionChangeRef = useRef(onSelectionChange);
  onSelectionChangeRef.current = onSelectionChange;

  const table = useTable({
    features,
    columns,
    data: rows,
    getRowId: (row) => row.id,
    // A radio list picks one row: selecting another clears the previous one.
    enableMultiRowSelection: false,
    state: { rowSelection },
    onRowSelectionChange: setRowSelection,
  });

  // New quote parameters: fall back to the preselected "Custom" row instead
  // of keeping an offer that was quoted for another quantity.
  useEffect(() => {
    setRowSelection((prev) =>
      prev[CUSTOM_ROW_ID] && Object.keys(prev).length === 1
        ? prev
        : { [CUSTOM_ROW_ID]: true },
    );
  }, [resetToken]);

  // Report the picked row, at most once per change: a quote that arrives
  // without touching the selection is not forwarded again.
  const lastEmittedRef = useRef<string | null>(null);

  useEffect(() => {
    const selectedId = Object.keys(rowSelection)[0];
    const selectedRow = rows.find((row) => row.id === selectedId);

    // The picked offer left the quote (or nothing is selected): check the
    // "Custom" row again rather than rendering a table with no checked radio.
    if (!selectedRow) {
      setRowSelection((prev) =>
        prev[CUSTOM_ROW_ID] && Object.keys(prev).length === 1
          ? prev
          : { [CUSTOM_ROW_ID]: true },
      );
      return;
    }

    const candidate = selectedRow.candidate;
    const key = candidate ? String(candidate.id) : CUSTOM_ROW_ID;
    if (lastEmittedRef.current === key) return;
    lastEmittedRef.current = key;
    onSelectionChangeRef.current(candidate);
  }, [rowSelection, rows]);

  return table;
};

export default useQuoteTable;
