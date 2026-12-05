import { createColumnHelper } from "@tanstack/react-table";
import type { Ingredient } from "../../types/ingredients.types";
import type { DataTableFeatures } from "./ingredient-features";
import IngredientDialog from "../IngredientDialog";
import DeleteRow from "./DeleteRow";

const columnHelper = createColumnHelper<DataTableFeatures, Ingredient>();

// The ingredient catalog keeps only the identity fields: name and the unit
// it is measured in. Pricing lives with the supplier presentations and is
// computed per recipe/product line, so no price column belongs here.
export const ingredientColumns = columnHelper.columns([
  columnHelper.accessor("name", {
    header: "Ingredient",
  }),
  columnHelper.display({
    id: "unit",
    header: "Unit",
    cell: (info) => info.row.original.unit.abbreviation,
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
