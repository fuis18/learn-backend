import { useRef, useState } from "react";
import type { ReactElement } from "react";
import { useQueryClient } from "@tanstack/react-query";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog";
import { Button } from "@/components/ui/button";
import AlertDialog from "@/components/AlertDialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { useAlert } from "@/hooks/useAlert";
import {
  formatImportError,
  isAcceptedFile,
  isBlankRow,
  parseTableFile,
  pick,
  rowError,
} from "@/lib/importFile";
import { createSupplier, listSuppliers } from "@/features/suppliers/api/suppliers.api";
import { SUPPLIERS_KEY } from "@/features/suppliers/hooks/keys";
import {
  supplierSchema,
  type SupplierInput,
} from "@/features/suppliers/types/suppliers.types";

interface SuppliersImportDialogProps {
  trigger?: ReactElement;
}

const FALLBACK_ERROR = "Error importing suppliers. Check your file.";

/**
 * Imports suppliers.csv (the rows of the supplier catalog, matched by name
 * so duplicates are skipped). Every row is validated before the single
 * POST, so a bad row never leaves a half-imported supplier list behind.
 */
const SuppliersImportDialog = ({ trigger }: SuppliersImportDialogProps) => {
  const inputRef = useRef<HTMLInputElement>(null);
  const queryClient = useQueryClient();
  const [open, setOpen] = useState(false);
  const [suppliersFile, setSuppliersFile] = useState<File | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [dragging, setDragging] = useState(false);
  const { alert, show, hide } = useAlert();

  const reset = () => {
    setSuppliersFile(null);
    setError(null);
  };

  const selectFile = (f: File) => {
    if (!isAcceptedFile(f)) {
      setError("Unsupported format. Use .csv, .xlsx or .xls");
      return;
    }
    setError(null);
    setSuppliersFile(f);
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
    if (!suppliersFile || loading) return;

    setLoading(true);
    setError(null);

    try {
      const [supplierRows, existing] = await Promise.all([
        parseTableFile(suppliersFile),
        listSuppliers(),
      ]);

      const supplierKeys = new Set(
        existing.map((supplier) => supplier.name.trim().toLowerCase()),
      );
      const pendingSuppliers: SupplierInput[] = [];
      let skipped = 0;

      supplierRows.forEach((row, index) => {
        if (isBlankRow(row)) return;
        const label = `Row ${index + 1} (${suppliersFile.name})`;
        const parsed = supplierSchema.safeParse({
          name: pick(row, "name", "supplier"),
          contact_email: pick(row, "contact_email", "contactEmail", "email"),
          phone: pick(row, "phone"),
        });
        if (!parsed.success) {
          throw rowError(label, formatImportError(parsed.error, "invalid row"));
        }

        const key = parsed.data.name.trim().toLowerCase();
        if (supplierKeys.has(key)) {
          skipped++;
          return;
        }

        supplierKeys.add(key);
        pendingSuppliers.push(parsed.data);
      });

      if (pendingSuppliers.length > 0) {
        await createSupplier(pendingSuppliers);
      }

      reset();
      show({
        variant: "success",
        title: "Import complete",
        description: `${pendingSuppliers.length} supplier(s) imported, ${skipped} skipped (duplicates).`,
      });

      void queryClient.invalidateQueries({ queryKey: SUPPLIERS_KEY });
    } catch (err) {
      console.error(err);
      setError(formatImportError(err, FALLBACK_ERROR));
    } finally {
      setLoading(false);
    }
  };

  return (
    <>
      <Dialog
        open={open}
        onOpenChange={(next) => {
          setOpen(next);
          if (!next) reset();
        }}
      >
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
            <DialogTitle>Import suppliers</DialogTitle>
          </DialogHeader>

          <Label
            htmlFor="suppliers-file-input"
            onDragOver={handleDragOver}
            onDragLeave={handleDragLeave}
            onDrop={handleDrop}
            className={`flex flex-col gap-2 items-center justify-center border-2 border-dashed p-8 rounded cursor-pointer transition-colors ${
              dragging ? "border-primary bg-primary/5" : "border-border"
            }`}
          >
            <span className="text-sm text-muted-foreground pointer-events-none">
              Drag a CSV or Excel file here
            </span>
          </Label>

          <Input
            ref={inputRef}
            id="suppliers-file-input"
            type="file"
            accept=".csv,.xlsx,.xls"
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

          {suppliersFile && (
            <p className="text-sm text-success">
              Selected file: {suppliersFile.name}
            </p>
          )}

          {error && <p className="text-sm text-destructive">{error}</p>}

          <Button
            disabled={!suppliersFile || loading}
            onClick={() => void handleImport()}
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

export default SuppliersImportDialog;
