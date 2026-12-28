import type { ReactElement } from "react";
import { Button } from "@/components/ui/button";
import ExportDialog from "@/components/ExportDialog";
import {
  exportSuppliersCsv,
  exportSuppliersExcel,
} from "@/features/suppliers/utils/exportSuppliers";

interface SuppliersExportDialogProps {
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

const SuppliersExportDialog = ({ trigger }: SuppliersExportDialogProps) => {
  const handleExport = async (format: string) =>
    format === "csv" ? exportSuppliersCsv() : exportSuppliersExcel();

  return (
    <ExportDialog
      trigger={
        trigger ?? (
          <Button type="button" variant="outline">
            Export
          </Button>
        )
      }
      title="Export suppliers"
      options={FORMAT_OPTIONS}
      defaultValue="csv"
      onExport={handleExport}
      successMessage={(fileName) => `Successfully Created File: ${fileName}`}
      errorMessage="Error exporting. Check your file."
    />
  );
};

export default SuppliersExportDialog;
