import type { ReactElement } from "react";
import { Button } from "@/components/ui/button";
import ExportDialog from "@/components/ExportDialog";
import {
  exportRecipesCsv,
  exportRecipesExcel,
} from "@/features/recipes/utils/exportRecipes";

interface RecipesExportDialogProps {
  trigger?: ReactElement;
}

// Same shape as SalesExportDialog: pick the format, export everything. The
// recipe catalog has no date range, so there is nothing else to filter by.
const FORMAT_OPTIONS = [
  {
    value: "excel",
    label: "Excel",
    description: "Workbook (.xlsx) — 3 sheets: Recipes, Steps, Ingredients",
  },
  {
    value: "csv",
    label: "CSV",
    description:
      "3 files: recipes.csv + recipe_steps.csv + recipe_ingredients.csv",
  },
];

const RecipesExportDialog = ({ trigger }: RecipesExportDialogProps) => {
  const handleExport = async (format: string) =>
    format === "excel" ? exportRecipesExcel() : exportRecipesCsv();

  return (
    <ExportDialog
      trigger={
        trigger ?? (
          <Button type="button" variant="outline">
            Export
          </Button>
        )
      }
      title="Export recipes"
      options={FORMAT_OPTIONS}
      defaultValue="excel"
      onExport={handleExport}
      successMessage={(fileName) =>
        `File created successfully: ${fileName}`
      }
      errorMessage="Could not export recipes. Please try again."
      exportLabel="Export"
      loadingLabel="Exporting..."
    />
  );
};

export default RecipesExportDialog;
