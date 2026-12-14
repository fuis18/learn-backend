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
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import AlertDialog from "@/components/AlertDialog";
import { useAlert } from "@/hooks/useAlert";
import { listIngredients } from "@/features/ingredients";
import { listUnits } from "@/features/units";
import type { CreateInventory, Inventory } from "../types/inventory.types";
import { inventorySchema } from "../types/inventory.types";
import { createInventory } from "../api/inventory.api";
import { parseInventoryFile } from "../utils/parseInventoryFile";
import {
  formatImportError,
  isAcceptedFile,
  isBlankRow,
  pick,
  rowError,
} from "@/lib/importFile";

interface InventoryImportDialogProps {
  trigger?: ReactElement;
  currentData: Inventory[];
  onImportSuccess?: () => void;
}

const FALLBACK_ERROR = "Error importing inventory. Check your file.";

const InventoryImportDialog = ({
  trigger,
  currentData,
  onImportSuccess,
}: InventoryImportDialogProps) => {
  const inputRef = useRef<HTMLInputElement>(null);
  const queryClient = useQueryClient();
  const [open, setOpen] = useState(false);
  const [file, setFile] = useState<File | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [dragging, setDragging] = useState(false);
  const { alert, show, hide } = useAlert();

  const selectFile = (f: File) => {
    if (!isAcceptedFile(f)) {
      setError("Unsupported format. Use .csv, .xlsx or .xls");
      return;
    }
    setError(null);
    setFile(f);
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

    // Rows are validated and resolved first, then created: a bad row must not
    // leave a half-imported catalog behind in the database.
    let created = 0;

    try {
      const [rows, ingredients, units] = await Promise.all([
        parseInventoryFile(file),
        listIngredients(),
        listUnits(),
      ]);

      const seen = new Set(
        currentData.map(
          (item) =>
            `${item.ingredientId}-${item.packageQuantity}-${item.unitId}`,
        ),
      );
      const pending: CreateInventory[] = [];
      let skipped = 0;

      rows.forEach((row, index) => {
        if (isBlankRow(row)) return;
        const label = `Row ${index + 1} (${file.name})`;

        const ingredientValue = pick(
          row,
          "ingredientId",
          "ingredient",
          "ingredientName",
        );
        const ingredient = /^\d+$/.test(ingredientValue)
          ? ingredients.find((item) => item.id === Number(ingredientValue))
          : ingredients.find(
              (item) =>
                item.name.trim().toLowerCase() ===
                ingredientValue.toLowerCase(),
            );

        if (!ingredient) {
          throw rowError(label, `unknown ingredient "${ingredientValue}"`);
        }

        const unitValue = pick(row, "unitId", "unit");
        const unit = /^\d+$/.test(unitValue)
          ? units.find((item) => item.id === Number(unitValue))
          : units.find(
              (item) =>
                item.abbreviation.toLowerCase() === unitValue.toLowerCase() ||
                item.name.toLowerCase() === unitValue.toLowerCase(),
            );

        const parsed = inventorySchema.safeParse({
          price: pick(row, "price"),
          ingredientId: ingredient.id,
          packageQuantity: pick(row, "packageQuantity", "quantity") || 1,
          unitId: unit?.id ?? ingredient.unitId,
        });
        if (!parsed.success) {
          throw rowError(label, formatImportError(parsed.error, "invalid row"));
        }

        // A presentation has no name of its own: rows of the same ingredient,
        // package and unit are the same presentation.
        const key = `${parsed.data.ingredientId}-${parsed.data.packageQuantity}-${parsed.data.unitId}`;
        if (seen.has(key)) {
          skipped++;
          return;
        }

        seen.add(key);
        pending.push(parsed.data);
      });

      for (const item of pending) {
        await createInventory(item);
        created++;
      }

      setOpen(false);
      setFile(null);
      void queryClient.invalidateQueries({ queryKey: ["inventory"] });
      void queryClient.invalidateQueries({ queryKey: ["ingredients"] });
      void queryClient.invalidateQueries({ queryKey: ["recipes"] });
      // The new presentation may become the cheapest one, which reprices the
      // recipes and the products that use the ingredient.
      void queryClient.invalidateQueries({ queryKey: ["products"] });
      show({
        variant: "success",
        title: "Import completed",
        description: `${created} presentation(s) imported, ${skipped} skipped (duplicate presentations).`,
      });
      onImportSuccess?.();
    } catch (err) {
      console.error(err);
      const message = formatImportError(err, FALLBACK_ERROR);
      setError(
        created > 0
          ? `${message} ${created} presentation(s) were already created; import again to add the rest (duplicates are skipped).`
          : message,
      );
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
            <DialogTitle>Import inventory</DialogTitle>
          </DialogHeader>

          <Label
            htmlFor="inventory-file-input"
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
            id="inventory-file-input"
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

export default InventoryImportDialog;
