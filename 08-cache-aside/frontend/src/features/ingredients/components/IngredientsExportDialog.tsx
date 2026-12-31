import type { ReactElement } from "react";
import { Button } from "@/components/ui/button";
import ExportDialog from "@/components/ExportDialog";
import {
  exportCatalogCsv,
  exportCatalogExcel,
  exportCatalogOds,
} from "../utils/exportCatalog";

interface IngredientsExportDialogProps {
  trigger?: ReactElement;
}

const FORMAT_OPTIONS = [
  {
    value: "csv",
    label: "CSV",
    description: "Two files: ingredients.csv + inventory.csv",
  },
  {
    value: "excel",
    label: "Excel",
    description: "One workbook with Ingredients and Inventory sheets",
  },
  {
    value: "ods",
    label: "OpenDocument",
    description:
      "One OpenDocument spreadsheet (.ods) with Ingredients and Inventory sheets",
  },
];

const IngredientsExportDialog = ({
  trigger,
}: IngredientsExportDialogProps) => {
  const handleExport = async (format: string) =>
    format === "csv"
      ? exportCatalogCsv()
      : format === "ods"
        ? exportCatalogOds()
        : exportCatalogExcel();

  return (
    <ExportDialog
      trigger={
        trigger ?? (
          <Button type="button" variant="outline">
            Export
          </Button>
        )
      }
      title="Export ingredients and presentations"
      options={FORMAT_OPTIONS}
      defaultValue="csv"
      onExport={handleExport}
      successMessage={(fileName) => `Successfully Created File: ${fileName}`}
      errorMessage="Error exporting. Check your file."
    />
  );
};

export default IngredientsExportDialog;
