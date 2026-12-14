import { createColumnHelper } from "@tanstack/react-table";
import { ChevronDown } from "lucide-react";
import type { Ingredient } from "../../types/ingredients.types";
import type { DataTableFeatures } from "./ingredient-features";
import IngredientDialog from "../IngredientDialog";
import DeleteRow from "./DeleteRow";

const columnHelper = createColumnHelper<DataTableFeatures, Ingredient>();

// Ingredient prices are per base unit and are usually fractions of a dollar
// (for example $0.0016 per gram), so the regular 2-decimal currency format
// would hide the value. Show up to 6 decimals instead.
const priceFormatter = new Intl.NumberFormat("en-US", {
  style: "currency",
  currency: "USD",
  minimumFractionDigits: 2,
  maximumFractionDigits: 6,
});

// Stock is stored with four decimals (NUMERIC(12,4)) but reads better
// without the trailing zeros the scale adds.
const stockFormatter = new Intl.NumberFormat("en-US", {
  maximumFractionDigits: 4,
});

export const ingredientColumns = columnHelper.columns([
  columnHelper.display({
    id: "expander",
    header: "",
    enableSorting: false,
    cell: (info) => {
      const row = info.row;
      const open = row.getIsExpanded();

      return (
        <button
          type="button"
          aria-expanded={open}
          aria-controls={`ingredient-presentations-${row.id}`}
          aria-label={open ? "Hide presentations" : "Show presentations"}
          onClick={row.getToggleExpandedHandler()}
          className="flex size-6 items-center justify-center rounded-md text-muted-foreground hover:bg-muted hover:text-foreground"
        >
          <ChevronDown
            className={`size-4 transition-transform ${open ? "rotate-180" : ""}`}
          />
        </button>
      );
    },
  }),
  columnHelper.accessor("name", {
    header: "Ingredient",
  }),
  // The stock cell carries the accordion toggle: the whole row opens the
  // panel with the ingredient's presentations, and this chevron is the
  // visible affordance (it points at what the row reveals).
  columnHelper.display({
    id: "stock",
    header: "Stock",
    cell: (info) => {
      const row = info.row;
      const ingredient = row.original;

      return (
        <span>
          {stockFormatter.format(ingredient.stock)}{" "}
          {ingredient.unit.abbreviation}
        </span>
      );
    },
  }),
  columnHelper.accessor("pricePerUnit", {
    header: "Price / unit",
    cell: (info) =>
      `${priceFormatter.format(info.getValue())} / ${info.row.original.unit.abbreviation}`,
  }),
  columnHelper.display({
    id: "actions",
    header: "Action",
    cell: (info) => (
      <div className="flex gap-2">
        <IngredientDialog ingredient={info.row.original} />
        <DeleteRow ingredient={info.row.original} />
      </div>
    ),
  }),
]);
