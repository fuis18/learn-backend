import { Button } from "@/components/ui/button";

export type DataMode = "import" | "export";
export type ExportFormat = "excel" | "ods" | "csv";

interface DataModeControlsProps {
  mode: DataMode;
  onModeChange: (mode: DataMode) => void;
  format: ExportFormat;
  onFormatChange: (format: ExportFormat) => void;
  selectedCount: number;
  exporting?: boolean;
  onExport: () => void;
}

const DataModeControls = ({
  mode,
  onModeChange,
  format,
  onFormatChange,
  selectedCount,
  exporting = false,
  onExport,
}: DataModeControlsProps) => {
  const formatDisabled = mode !== "export";

  return (
    <div className="flex flex-wrap items-center gap-3">
      <div className="flex items-center gap-2" role="group" aria-label="Mode">
        <span className="text-xs font-medium text-muted-foreground">Mode</span>
        <Button
          type="button"
          size="sm"
          variant={mode === "import" ? "default" : "outline"}
          aria-pressed={mode === "import"}
          onClick={() => onModeChange("import")}
        >
          Import
        </Button>
        <Button
          type="button"
          size="sm"
          variant={mode === "export" ? "default" : "outline"}
          aria-pressed={mode === "export"}
          onClick={() => onModeChange("export")}
        >
          Export
        </Button>
      </div>

      <div className="flex items-center gap-2" role="group" aria-label="Format">
        <span className="text-xs font-medium text-muted-foreground">Format</span>
        <Button
          type="button"
          size="sm"
          variant={format === "excel" ? "default" : "outline"}
          aria-pressed={format === "excel"}
          disabled={formatDisabled}
          onClick={() => onFormatChange("excel")}
        >
          Excel
        </Button>
        <Button
          type="button"
          size="sm"
          variant={format === "ods" ? "default" : "outline"}
          aria-pressed={format === "ods"}
          disabled={formatDisabled}
          onClick={() => onFormatChange("ods")}
        >
          ODS
        </Button>
        <Button
          type="button"
          size="sm"
          variant={format === "csv" ? "default" : "outline"}
          aria-pressed={format === "csv"}
          disabled={formatDisabled}
          onClick={() => onFormatChange("csv")}
        >
          CSV
        </Button>
      </div>

      {mode === "export" && (
        <Button
          type="button"
          size="sm"
          onClick={onExport}
          disabled={selectedCount === 0 || exporting}
        >
          {exporting ? "Exporting..." : `Export selected (${selectedCount})`}
        </Button>
      )}
    </div>
  );
};

export default DataModeControls;
