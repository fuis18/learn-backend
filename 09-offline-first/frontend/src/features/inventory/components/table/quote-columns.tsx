import { createColumnHelper } from "@tanstack/react-table";
import { CURRENCY_FORMATTERS } from "@/config";
import type { QuoteCandidate } from "../../types/inventory.types";
import type { QuoteFeatures } from "./quote-features";

/** Row of the comparison: the preselected "Custom" row (no offer, total 0)
 *  or one supplier offer. The id doubles as the row id, which is what the
 *  row selection state keys on. */
export interface QuoteRow {
  id: string;
  candidate: QuoteCandidate | null;
}

/** The "Custom" row stands for "add without supplier": no package, no
 *  amount, no leftover and a zero total. */
export const CUSTOM_ROW_ID = "custom";

interface QuoteColumnOptions {
  /** Unit the amounts and leftovers are expressed in (the ingredient's). */
  unit: string;
  /** Shared radio-group name, so the browser enforces a single check. */
  groupId: string;
}

const columnHelper = createColumnHelper<QuoteFeatures, QuoteRow>();

const priceFormatter = CURRENCY_FORMATTERS.USD;

// TanStack column defs carry no className, so the component asks for the
// class of each column instead: the numeric columns are right-aligned (the
// supplier and package cells keep the table's default alignment).
const RIGHT_ALIGNED_COLUMNS = new Set(["amount", "total", "leftover", "score"]);

/** Class for the <TableHead> of a column, or undefined for the default. */
export const quoteHeaderClass = (columnId: string): string | undefined =>
  RIGHT_ALIGNED_COLUMNS.has(columnId) ? "text-right" : undefined;

/** Same as above for the <TableCell>, plus the medium weight of the
 *  supplier name. */
export const quoteCellClass = (columnId: string): string | undefined =>
  columnId === "supplier" ? "font-medium" : quoteHeaderClass(columnId);

export const getQuoteColumns = ({ unit, groupId }: QuoteColumnOptions) =>
  columnHelper.columns([
    columnHelper.display({
      id: "supplier",
      header: "Supplier",
      cell: (info) => {
        const { row } = info;
        const { candidate } = row.original;
        return (
          <>
            <label className="flex cursor-pointer items-center gap-2">
              <input
                type="radio"
                name={groupId}
                checked={row.getIsSelected()}
                onChange={() => row.toggleSelected(true)}
                className="accent-primary"
              />
              {candidate ? candidate.supplier.name : "Custom"}
            </label>
            {candidate?.best && (
              <span className="ml-1 text-xs text-success">★ best</span>
            )}
          </>
        );
      },
    }),
    columnHelper.display({
      id: "package",
      header: "Package",
      cell: (info) => {
        const { candidate } = info.row.original;
        return candidate
          ? `${candidate.packageQuantity} ${candidate.unit} × ${candidate.packages}`
          : "—";
      },
    }),
    columnHelper.display({
      id: "amount",
      header: "Amount",
      cell: (info) => {
        const { candidate } = info.row.original;
        return candidate ? `${candidate.amount} ${unit}` : "—";
      },
    }),
    columnHelper.display({
      id: "total",
      header: "Total",
      cell: (info) =>
        priceFormatter.format(info.row.original.candidate?.total ?? 0),
    }),
    columnHelper.display({
      id: "leftover",
      header: "Leftover",
      cell: (info) => {
        const { candidate } = info.row.original;
        return candidate && candidate.leftover > 0
          ? `${candidate.leftover} ${unit}`
          : "—";
      },
    }),
    columnHelper.display({
      id: "score",
      header: "Score",
      cell: (info) => {
        const { candidate } = info.row.original;
        return candidate ? priceFormatter.format(candidate.score) : "—";
      },
    }),
  ]);
