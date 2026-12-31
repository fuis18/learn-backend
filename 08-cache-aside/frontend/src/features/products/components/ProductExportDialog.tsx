import type { ReactElement } from "react";
import { Button } from "@/components/ui/button";
import ExportDialog from "@/components/ExportDialog";
import {
  exportProductsCsv,
  exportProductsExcel,
  exportProductsOds,
} from "../utils/exportProducts";

interface ProductExportDialogProps {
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
  {
    value: "ods",
    label: "OpenDocument",
    description: "OpenDocument spreadsheet (.ods)",
  },
];

const ProductExportDialog = ({ trigger }: ProductExportDialogProps) => {
  const handleExport = async (format: string) =>
    format === "csv"
      ? exportProductsCsv()
      : format === "ods"
        ? exportProductsOds()
        : exportProductsExcel();

  return (
    <ExportDialog
      trigger={
        trigger ?? (
          <Button type="button" variant="outline">
            Export
          </Button>
        )
      }
      title="Export products"
      options={FORMAT_OPTIONS}
      defaultValue="csv"
      onExport={handleExport}
      successMessage={(fileName) => `Successfully Created File: ${fileName}`}
      errorMessage="Error exporting. Check your file."
    />
  );
};

export default ProductExportDialog;
