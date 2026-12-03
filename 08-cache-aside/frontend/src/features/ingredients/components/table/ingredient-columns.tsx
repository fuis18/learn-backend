import { createColumnHelper } from "@tanstack/react-table";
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

export const ingredientColumns = columnHelper.columns([
  columnHelper.accessor("id", {
    header: "ID",
  }),
  columnHelper.accessor("name", {
    header: "Ingredient",
  }),
  columnHelper.display({
    id: "unit",
    header: "Base unit",
    cell: (info) => info.row.original.unit.abbreviation,
  }),
  columnHelper.accessor("pricePerUnit", {
    header: "Price / unit",
    cell: (info) =>
      `${priceFormatter.format(info.getValue())} / ${info.row.original.unit.abbreviation}`,
  }),
  columnHelper.accessor("presentationCount", {
    header: "Presentations",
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
