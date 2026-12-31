import { useEffect, useRef, useState } from "react";
import { cn } from "cn";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { getFileExtension } from "@/lib/importFile";
import type { DataCardDef } from "../categories";

export type PickerMode = "excel" | "csv";

export interface PickerSelection {
  mode: PickerMode;
  /**
   * The selected files. In CSV mode each entry carries the category of the
   * input it came from; the Excel workbook travels unassigned so its sheets
   * are matched by name.
   */
  files: { file: File; categoryId: string | null }[];
}

interface FilePickerDialogProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  card: DataCardDef | null;
  error?: string | null;
  loading?: boolean;
  /** A selection made through the dialog inputs (explicit categories). */
  onImport: (selection: PickerSelection) => void;
  /** Files dropped on the dialog: handed over to the wide drop modal. */
  onDropFiles: (files: File[]) => void;
}

/**
 * Import dialog of a catalog card. It opens on the format choice (Excel
 * workbook or one CSV per category) so a first-time user also sees the drop
 * zone and knows files can be dragged anywhere on the page.
 */
const FilePickerDialog = ({
  open,
  onOpenChange,
  card,
  error,
  loading = false,
  onImport,
  onDropFiles,
}: FilePickerDialogProps) => {
  const inputRef = useRef<HTMLInputElement>(null);
  const [mode, setMode] = useState<PickerMode>("excel");
  const [excelFile, setExcelFile] = useState<File | null>(null);
  const [csvFiles, setCsvFiles] = useState<Record<string, File | null>>({});
  const [localError, setLocalError] = useState<string | null>(null);
  const [dragging, setDragging] = useState(false);

  useEffect(() => {
    if (!open) return;
    setMode("excel");
    setExcelFile(null);
    setCsvFiles({});
    setLocalError(null);
    setDragging(false);
  }, [open]);

  const categories = card?.categories ?? [];

  const selectExcelFile = (file: File) => {
    if (![".xlsx", ".xls", ".ods"].includes(getFileExtension(file.name))) {
      setLocalError("Unsupported format. Use .xlsx, .xls or .ods");
      return;
    }
    setLocalError(null);
    setExcelFile(file);
  };

  const selectCsvFile = (categoryId: string, file: File) => {
    if (getFileExtension(file.name) !== ".csv") {
      setLocalError("Unsupported format. Use .csv");
      return;
    }
    setLocalError(null);
    setCsvFiles((prev) => ({ ...prev, [categoryId]: file }));
  };

  const handleDrop = (event: React.DragEvent) => {
    event.preventDefault();
    setDragging(false);
    const files = Array.from(event.dataTransfer.files ?? []);
    if (files.length > 0) onDropFiles(files);
  };

  const csvComplete = categories.every((category) => csvFiles[category.id]);
  const ready = mode === "excel" ? excelFile !== null : csvComplete;
  const shownError = localError ?? error ?? null;

  const handleImport = () => {
    if (!card || !ready || loading) return;

    if (mode === "excel") {
      onImport({
        mode,
        files: [{ file: excelFile as File, categoryId: null }],
      });
      return;
    }

    onImport({
      mode,
      files: categories.map((category) => ({
        file: csvFiles[category.id] as File,
        categoryId: category.id,
      })),
    });
  };

  const formatOptions = card
    ? [
        {
          value: "excel" as const,
          label: "Excel",
          description: `One workbook (.xlsx/.ods): ${card.sheetHints.join(", ")} sheets`,
        },
        {
          value: "csv" as const,
          label: "CSV",
          description:
            categories.length === 1
              ? `One file: ${categories[0].fileHint}`
              : `${categories.length} files: ${categories
                  .map((category) => category.fileHint)
                  .join(", ")}`,
        },
      ]
    : [];

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-md">
        <DialogHeader>
          <DialogTitle>
            {card ? `Import ${card.title.toLowerCase()}` : ""}
          </DialogTitle>
        </DialogHeader>

        <div
          className="flex flex-col gap-2"
          role="radiogroup"
          aria-label={`Import ${card?.title.toLowerCase() ?? ""} format`}
        >
          {formatOptions.map((option) => {
            const selected = option.value === mode;
            return (
              <Label
                key={option.value}
                className={cn(
                  "flex items-center gap-3 rounded-md border p-3 cursor-pointer transition-colors",
                  selected ? "border-primary bg-primary/5" : "border-border",
                )}
              >
                <input
                  type="radio"
                  name={`${card?.id ?? "data"}-import-format`}
                  value={option.value}
                  checked={selected}
                  onChange={() => {
                    setMode(option.value);
                    setLocalError(null);
                  }}
                  className="accent-primary"
                />
                <div>
                  <p className="text-sm font-medium">{option.label}</p>
                  <p className="text-xs text-muted-foreground">
                    {option.description}
                  </p>
                </div>
              </Label>
            );
          })}
        </div>

        {mode === "excel" ? (
          <>
            <div
              onDragOver={(event) => {
                event.preventDefault();
                setDragging(true);
              }}
              onDragLeave={(event) => {
                event.preventDefault();
                setDragging(false);
              }}
              onDrop={handleDrop}
              className={cn(
                "flex flex-col items-center justify-center gap-2 rounded-md border-2 border-dashed p-8 transition-colors",
                dragging ? "border-primary bg-primary/5" : "border-border",
              )}
            >
              <p className="text-sm text-muted-foreground">
                Drop CSV, Excel or ODS files here
              </p>
              <Input
                ref={inputRef}
                id="data-file-picker-input"
                type="file"
                accept=".xlsx,.xls,.ods"
                className="hidden"
                aria-label="Import file"
                onChange={(event) => {
                  const selected = event.target.files?.[0];
                  if (selected) selectExcelFile(selected);
                  event.target.value = "";
                }}
              />
              <Button
                type="button"
                variant="outline"
                size="sm"
                onClick={() => inputRef.current?.click()}
              >
                Search the device
              </Button>
            </div>

            {excelFile && (
              <p className="text-sm text-success">
                Selected file: {excelFile.name}
              </p>
            )}
          </>
        ) : (
          <div className="flex flex-col gap-3">
            {categories.map((category) => (
              <div key={category.id} className="flex flex-col gap-1">
                <Label htmlFor={`data-file-picker-csv-${category.key}`}>
                  {category.label} file
                </Label>
                <Input
                  id={`data-file-picker-csv-${category.key}`}
                  type="file"
                  accept=".csv"
                  onChange={(event) => {
                    const selected = event.target.files?.[0];
                    if (selected) selectCsvFile(category.id, selected);
                    event.target.value = "";
                  }}
                />
                {csvFiles[category.id] && (
                  <p className="text-xs text-success">
                    {csvFiles[category.id]?.name}
                  </p>
                )}
                <p className="text-xs text-muted-foreground">
                  {category.fileHint}
                </p>
              </div>
            ))}

            {categories.length > 1 && (
              <p className="text-xs text-muted-foreground">
                The files come from the same export. Import is enabled once all
                are selected.
              </p>
            )}
          </div>
        )}

        {shownError && (
          <p className="text-sm text-destructive">{shownError}</p>
        )}

        <Button
          disabled={!ready || loading}
          onClick={handleImport}
          className="w-full"
        >
          {loading ? "Importing..." : "Import"}
        </Button>
      </DialogContent>
    </Dialog>
  );
};

export default FilePickerDialog;
