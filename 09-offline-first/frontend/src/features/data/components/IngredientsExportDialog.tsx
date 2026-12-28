import type { ReactElement } from "react";
import { Button } from "@/components/ui/button";
import ExportDialog from "@/components/ExportDialog";
import {
  exportIngredientsCsv,
  exportIngredientsExcel,
} from "@/features/ingredients/utils/exportIngredients";

interface IngredientsExportDialogProps {
  trigger?: ReactElement;
}

const FORMAT_OPTIONS = [
  {
    value: "csv",
    label: "CSV",
    description: "Comma separated file (.csv)",
  },
  {
    value: "excel",
    label: "Excel",
    description: "Excel workbook (.xlsx)",
  },
];

const IngredientsExportDialog = ({ trigger }: IngredientsExportDialogProps) => {
  const handleExport = async (format: string) =>
    format === "csv" ? exportIngredientsCsv() : exportIngredientsExcel();

  return (
    <ExportDialog
      trigger={
        trigger ?? (
          <Button type="button" variant="outline">
            Export
          </Button>
        )
      }
      title="Export ingredients"
      options={FORMAT_OPTIONS}
      defaultValue="csv"
      onExport={handleExport}
      successMessage={(fileName) => `Successfully Created File: ${fileName}`}
      errorMessage="Error exporting. Check your file."
    />
  );
};

export default IngredientsExportDialog;
