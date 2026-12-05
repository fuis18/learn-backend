import type { ReactElement } from "react";
import { Button } from "@/components/ui/button";
import ExportDialog from "@/components/ExportDialog";
import {
  exportRecipesCsv,
  exportRecipesExcel,
} from "../utils/exportRecipes";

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
        `Archivo Creado Correctamente: ${fileName}`
      }
      errorMessage="No se pudo exportar las recetas. Intenta de nuevo."
      exportLabel="Exportar"
      loadingLabel="Exportando..."
    />
  );
};

export default RecipesExportDialog;
