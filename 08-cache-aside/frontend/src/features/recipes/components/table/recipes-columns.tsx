import { createColumnHelper } from "@tanstack/react-table";
import type { DifficultyLevel, Recipe } from "../../types/recipes.types";
import type { DataTableFeatures } from "./recipes-features";
import DeleteRecipe from "./DeleteRecipe";
import { CURRENCY_FORMATTERS } from "@/config";

const columnHelper = createColumnHelper<DataTableFeatures, Recipe>();

const priceFormatter = CURRENCY_FORMATTERS.USD;

const levelClassName: Record<DifficultyLevel, string> = {
  Easy: "bg-success/15 text-success",
  Medium: "bg-amber-500/15 text-amber-600 dark:text-amber-400",
  Hard: "bg-destructive/15 text-destructive",
};

interface RecipeColumnOptions {
  onDelete: (id: number) => void;
}

export const getRecipesColumns = ({ onDelete }: RecipeColumnOptions) =>
  columnHelper.columns([
    columnHelper.accessor("name", {
      header: "Recipe",
      cell: (info) => (
        <div className="flex min-w-0 flex-col gap-0.5">
          <span className="truncate font-medium">{info.getValue()}</span>
          {info.row.original.tags.length > 0 && (
            <span className="flex flex-wrap gap-1">
              {info.row.original.tags.map((tag) => (
                <span
                  key={tag}
                  className="rounded-sm bg-muted px-1.5 py-0.5 text-[10px] text-muted-foreground"
                >
                  {tag}
                </span>
              ))}
            </span>
          )}
        </div>
      ),
    }),
    columnHelper.accessor("level", {
      header: "Level",
      cell: (info) => (
        <span
          className={`inline-flex rounded-sm px-1.5 py-0.5 text-xs font-medium ${levelClassName[info.getValue()]}`}
        >
          {info.getValue()}
        </span>
      ),
    }),
    columnHelper.accessor("servingSize", {
      header: "Serves",
    }),
    columnHelper.display({
      id: "time",
      header: "Time",
      cell: (info) => {
        const recipe = info.row.original;
        return `${recipe.preparationTime + recipe.cookingTime} min`;
      },
    }),
    columnHelper.accessor("totalPrice", {
      header: "Cost",
      cell: (info) => priceFormatter.format(info.getValue()),
    }),
    columnHelper.accessor("pricePerServing", {
      header: "Per serving",
      cell: (info) => priceFormatter.format(info.getValue()),
    }),
    columnHelper.display({
      id: "actions",
      header: "Action",
      cell: (info) => (
        <DeleteRecipe recipe={info.row.original} onDelete={onDelete} />
      ),
    }),
  ]);
