import { createColumnHelper } from "@tanstack/react-table";
import type { Presentation } from "../../types/presentations.types";
import type { PresentationsFeatures } from "./presentations-features";
import PresentationDialog from "../PresentationDialog";
import DeleteRow from "./DeleteRow";
import { CURRENCY_FORMATTERS } from "@/config";

const columnHelper = createColumnHelper<PresentationsFeatures, Presentation>();

// Price per base unit is usually a fraction of a dollar (for example
// $0.0016 per gram), so the regular 2-decimal currency format would hide
// the value. Show up to 6 decimals instead.
const pricePerBaseFormatter = new Intl.NumberFormat("en-US", {
  style: "currency",
  currency: "USD",
  minimumFractionDigits: 2,
  maximumFractionDigits: 6,
});

const priceFormatter = CURRENCY_FORMATTERS.USD;

// The table renders without a header (it lives inside the supplier
// accordion panel), so the package and its price share one cell:
// "1000 g — $2.50".
export const presentationsColumns = columnHelper.columns([
  columnHelper.display({
    id: "ingredient",
    cell: (info) => info.row.original.ingredient.name,
  }),
  columnHelper.display({
    id: "package-price",
    cell: (info) => {
      const item = info.row.original;
      return `${item.packageQuantity} ${item.unit.abbreviation} — ${priceFormatter.format(item.price)}`;
    },
  }),
  columnHelper.accessor("pricePerBaseUnit", {
    cell: (info) => pricePerBaseFormatter.format(info.getValue()),
  }),
  columnHelper.display({
    id: "actions",
    cell: (info) => (
      <div className="flex gap-2">
        <PresentationDialog presentation={info.row.original} />
        <DeleteRow presentation={info.row.original} />
      </div>
    ),
  }),
]);
