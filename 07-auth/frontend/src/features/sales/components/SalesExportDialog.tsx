import { useEffect, useState } from "react";
import type { DateRange } from "react-day-picker";
import { format, parse } from "date-fns";
import { CalendarIcon } from "lucide-react";
import ExportDialog from "@/components/ExportDialog";
import { Button } from "@/components/ui/button";
import { ButtonGroup } from "@/components/ui/button-group";
import { Calendar } from "@/components/ui/calendar";
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/components/ui/popover";
import {
  exportSalesExcel,
  exportSalesCsv,
  exportSalesOds,
} from "../utils/exportSales";

type ExportMode = "range" | "all";

interface DateFilter {
  from?: string;
  to?: string;
  timeFrom?: string;
  timeTo?: string;
}

interface SalesExportDialogProps {
  children?: React.ReactElement;
  dateRange?: DateFilter;
}

const FORMAT_OPTIONS = [
  {
    value: "excel",
    label: "Excel",
    description: "Libro de Excel (.xlsx) — 2 hojas: Sales y SaleItems",
  },
  {
    value: "ods",
    label: "OpenDocument",
    description: "Hoja de cálculo OpenDocument (.ods) — 2 hojas: Sales y SaleItems",
  },
  {
    value: "csv",
    label: "CSV",
    description: "2 archivos separados: ventas.csv + ventas_detalle.csv",
  },
];

const toDateRange = (from?: string, to?: string): DateRange | undefined => {
  if (!from || !to) return undefined;
  return {
    from: parse(from, "yyyy-MM-dd", new Date()),
    to: parse(to, "yyyy-MM-dd", new Date()),
  };
};

const SalesExportDialog = ({ children, dateRange }: SalesExportDialogProps) => {
  const [mode, setMode] = useState<ExportMode>("all");
  const [calendarOpen, setCalendarOpen] = useState(false);
  const [date, setDate] = useState<DateRange | undefined>(() =>
    toDateRange(dateRange?.from, dateRange?.to),
  );

  useEffect(() => {
    setDate(toDateRange(dateRange?.from, dateRange?.to));
  }, [dateRange]);

  const rangeFilter: DateFilter | undefined =
    date?.from && date?.to
      ? {
          from: format(date.from, "yyyy-MM-dd"),
          to: format(date.to, "yyyy-MM-dd"),
          timeFrom: dateRange?.timeFrom,
          timeTo: dateRange?.timeTo,
        }
      : undefined;

  const handleExport = async (formatValue: string) => {
    const filter = mode === "range" ? rangeFilter : undefined;
    if (formatValue === "excel") return exportSalesExcel(filter);
    if (formatValue === "ods") return exportSalesOds(filter);
    return exportSalesCsv(filter);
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
      disabled={mode === "range" && !rangeFilter}
    >
      <ButtonGroup className="w-full">
        <Button
          type="button"
          variant={mode === "all" ? "default" : "outline"}
          className="grow"
          aria-pressed={mode === "all"}
          onClick={() => setMode("all")}
        >
          Exportar todos
        </Button>
        <Button
          type="button"
          variant={mode === "range" ? "default" : "outline"}
          className="grow"
          aria-pressed={mode === "range"}
          onClick={() => setMode("range")}
        >
          Exportar por rango
        </Button>
      </ButtonGroup>

      {mode === "range" && (
        <div className="flex flex-col items-center gap-2">
          <Popover open={calendarOpen} onOpenChange={setCalendarOpen}>
            <PopoverTrigger
              render={
                <Button type="button" variant="outline" className="w-full" />
              }
            >
              <CalendarIcon />
              {date?.from && date?.to
                ? `${format(date.from, "dd/MM/yyyy")} - ${format(date.to, "dd/MM/yyyy")}`
                : "Seleccionar fecha"}
            </PopoverTrigger>
            <PopoverContent className="w-auto p-4 text-center" align="start">
              <Calendar
                mode="range"
                defaultMonth={date?.from ?? new Date()}
                selected={date}
                onSelect={setDate}
                numberOfMonths={1}
              />
              <Button
                type="button"
                className="mt-2"
                onClick={() => setCalendarOpen(false)}
              >
                Filter
              </Button>
            </PopoverContent>
          </Popover>

          {dateRange?.timeFrom && dateRange?.timeTo && (
            <p className="text-xs text-muted-foreground text-center">
              Horario: {dateRange.timeFrom} - {dateRange.timeTo}
            </p>
          )}
        </div>
      )}
    </ExportDialog>
  );
};

export default SalesExportDialog;
