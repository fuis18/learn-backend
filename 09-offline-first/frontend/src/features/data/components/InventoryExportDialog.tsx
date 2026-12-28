import type { ReactElement } from "react";
import { Button } from "@/components/ui/button";
import ExportDialog from "@/components/ExportDialog";
import {
  exportInventoryCsv,
  exportInventoryExcel,
} from "@/features/inventory/utils/exportInventory";

interface InventoryExportDialogProps {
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

const InventoryExportDialog = ({ trigger }: InventoryExportDialogProps) => {
  const handleExport = async (format: string) =>
    format === "csv" ? exportInventoryCsv() : exportInventoryExcel();

  return (
    <ExportDialog
      trigger={
        trigger ?? (
          <Button type="button" variant="outline">
            Export
          </Button>
        )
      }
      title="Export inventory"
      options={FORMAT_OPTIONS}
      defaultValue="csv"
      onExport={handleExport}
      successMessage={(fileName) => `Successfully Created File: ${fileName}`}
      errorMessage="Error exporting. Check your file."
    />
  );
};

export default InventoryExportDialog;
