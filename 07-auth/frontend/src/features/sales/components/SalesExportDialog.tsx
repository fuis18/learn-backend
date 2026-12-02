import { useState } from "react";
import ExportDialog from "@/components/ExportDialog";
import { Button } from "@/components/ui/button";
import { ButtonGroup } from "@/components/ui/button-group";
import { exportSalesExcel, exportSalesCsv } from "../utils/exportSales";

type ExportMode = "range" | "all";

interface SalesExportDialogProps {
  children?: React.ReactElement;
  dateRange?: {
    from?: string;
    to?: string;
    timeFrom?: string;
    timeTo?: string;
  };
}

const FORMAT_OPTIONS = [
  {
    value: "excel",
    label: "Excel",
    description: "Libro de Excel (.xlsx) — 2 hojas: Sales y SaleItems",
  },
  {
    value: "csv",
    label: "CSV",
    description: "2 archivos separados: ventas.csv + ventas_detalle.csv",
  },
];

const SalesExportDialog = ({ children, dateRange }: SalesExportDialogProps) => {
  const [mode, setMode] = useState<ExportMode>("range");

  const rangeLabel =
    dateRange?.from && dateRange?.to
      ? `${dateRange.from} → ${dateRange.to}${dateRange.timeFrom && dateRange.timeTo ? ` (${dateRange.timeFrom} - ${dateRange.timeTo})` : ""}`
      : null;

  const handleExport = async (format: string) => {
    const date = mode === "range" ? dateRange : undefined;
    return format === "excel"
      ? exportSalesExcel(date)
      : exportSalesCsv(date);
  };

  return (
    <ExportDialog
      trigger={
        children ?? (
          <Button type="button" variant="outline">
            Exportar
          </Button>
        )
      }
      title="Exportar ventas"
      options={FORMAT_OPTIONS}
      defaultValue="excel"
      onExport={handleExport}
      successMessage={(fileName) =>
        `Archivo Creado Correctamente: ${fileName}`
      }
      errorMessage="No se pudo exportar las ventas. Intenta de nuevo."
      exportLabel="Exportar"
      loadingLabel="Exportando..."
      disabled={mode === "range" && !rangeLabel}
    >
      <ButtonGroup className="w-full">
        <Button
          type="button"
          variant={mode === "range" ? "default" : "outline"}
          className="grow"
          aria-pressed={mode === "range"}
          onClick={() => setMode("range")}
        >
          Exportar por rango
        </Button>
        <Button
          type="button"
          variant={mode === "all" ? "default" : "outline"}
          className="grow"
          aria-pressed={mode === "all"}
          onClick={() => setMode("all")}
        >
          Exportar todos
        </Button>
      </ButtonGroup>

      {mode === "range" && rangeLabel && (
        <p className="text-xs text-muted-foreground text-center">
          {rangeLabel}
        </p>
      )}

      {mode === "range" && !rangeLabel && (
        <p className="text-xs text-destructive text-center">
          No hay rango de fechas seleccionado
        </p>
      )}
    </ExportDialog>
  );
};

export default SalesExportDialog;
