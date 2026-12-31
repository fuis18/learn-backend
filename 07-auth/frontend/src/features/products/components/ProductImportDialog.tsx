import { useRef, useState } from "react";
import type { ReactElement } from "react";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import AlertDialog from "@/components/AlertDialog";
import { useAlert } from "@/hooks/useAlert";
import { getErrorMessage } from "@/lib/errors";
import { importProducts } from "@/features/products/api/products.api";
import type { ImportItem } from "@/features/products/types/products.types";
import { parseProductsFile } from "../utils/parseProductsFile";

interface ImportProductDialogProps {
  /** Element rendered as the trigger button that opens the dialog. */
  trigger?: ReactElement;
  onFileUpload?: (file: File) => void;
  onImportSuccess?: () => void;
}

const ACCEPTED_EXTENSIONS = [".csv", ".xlsx", ".xls", ".ods"];

function isAcceptedFile(file: File): boolean {
  return ACCEPTED_EXTENSIONS.some((ext) =>
    file.name.toLowerCase().endsWith(ext),
  );
}

const ImportProductDialog = ({
  trigger,
  onFileUpload,
  onImportSuccess,
}: ImportProductDialogProps) => {
  const inputRef = useRef<HTMLInputElement>(null);
  const [open, setOpen] = useState(false);
  const [file, setFile] = useState<File | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [dragging, setDragging] = useState(false);
  const { alert, show, hide } = useAlert();

  const selectFile = (f: File) => {
    if (!isAcceptedFile(f)) {
      setError("Unsupported format. Use .csv, .xlsx, .xls or .ods");
      return;
    }
    setError(null);
    setFile(f);
    onFileUpload?.(f);
  };

  const handleFileChange = (e: React.ChangeEvent<HTMLInputElement>) => {
    const selected = e.target.files?.[0];
    if (selected) selectFile(selected);
  };

  const handleDragOver = (e: React.DragEvent) => {
    e.preventDefault();
    setDragging(true);
  };

  const handleDragLeave = (e: React.DragEvent) => {
    e.preventDefault();
    setDragging(false);
  };

  const handleDrop = (e: React.DragEvent) => {
    e.preventDefault();
    setDragging(false);
    const dropped = e.dataTransfer.files[0];
    if (dropped) selectFile(dropped);
  };

  const handleImport = async () => {
    if (!file) return;

    setLoading(true);
    setError(null);

    try {
      const rows = await parseProductsFile(file);

      // Every row travels in one POST /api/products request ({ values }):
      // the backend validates the whole file, detects the
      // new/updated/unchanged rows and writes the batch in a single
      // transaction (all or nothing).
      const items: ImportItem[] = rows.map((row) => ({
        code: row.code.trim(),
        name: row.name,
        price: Number(row.price),
        // The file may carry an optional stock column: without it the
        // existing stock stays untouched and new products start at 0 (the
        // database default too).
        stock:
          row.stock == null || row.stock.trim() === ""
            ? null
            : Number(row.stock),
      }));

      const result = await importProducts(items);

      setOpen(false);
      setFile(null);
      show({
        variant: "success",
        title: "Import completed",
        description: `${result.imported} imported, ${result.updated} updated, ${result.skipped} omitted (no changes).`,
      });
      onImportSuccess?.();
    } catch (err) {
      setError(
        getErrorMessage(err, "Error importing products. Check your file."),
      );
      console.error(err);
    } finally {
      setLoading(false);
    }
  };

  return (
    <>
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogTrigger
          render={
            trigger ?? (
              <Button type="button" variant="outline">
                Import
              </Button>
            )
          }
        />

        <DialogContent className="max-w-md">
          <DialogHeader>
            <DialogTitle>Import products</DialogTitle>
          </DialogHeader>

          <Label
            htmlFor="product-file-input"
            onDragOver={handleDragOver}
            onDragLeave={handleDragLeave}
            onDrop={handleDrop}
            className={`flex flex-col gap-2 items-center justify-center border-2 border-dashed p-8 rounded cursor-pointer transition-colors ${
              dragging ? "border-primary bg-primary/5" : "border-border"
            }`}
          >
            <span className="text-sm text-muted-foreground pointer-events-none">
              Drag a CSV, Excel or ODS file here
            </span>
          </Label>

          <Input
            ref={inputRef}
            id="product-file-input"
            type="file"
            accept=".csv,.xlsx,.xls,.ods"
            className="hidden"
            onChange={handleFileChange}
          />
          <Button
            variant="outline"
            className="w-full"
            onClick={() => inputRef.current?.click()}
          >
            Search the device
          </Button>

          {file && (
            <p className="text-sm text-success">Selected file: {file.name}</p>
          )}
          {error && <p className="text-sm text-destructive">{error}</p>}

          <Button
            disabled={!file || loading}
            onClick={handleImport}
            className="w-full"
          >
            {loading ? "Importing..." : "Import"}
          </Button>
        </DialogContent>
      </Dialog>

      <AlertDialog
        open={alert.open}
        onOpenChange={(next) => {
          if (!next) hide();
        }}
        variant={alert.variant}
        title={alert.title}
        description={alert.description}
      />
    </>
  );
};

export default ImportProductDialog;
