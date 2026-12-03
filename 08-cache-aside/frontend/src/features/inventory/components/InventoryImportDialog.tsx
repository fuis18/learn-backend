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
import { getErrorMessage } from "@/lib/errors";
import { listIngredients } from "@/features/ingredients";
import { listUnits } from "@/features/units";
import type { Inventory } from "../types/inventory.types";
import { inventorySchema } from "../types/inventory.types";
import { createInventory } from "../api/inventory.api";
import { parseInventoryFile } from "../utils/parseInventoryFile";

interface InventoryImportDialogProps {
  trigger?: ReactElement;
  currentData: Inventory[];
  onImportSuccess?: () => void;
}

const ACCEPTED_EXTENSIONS = [".csv", ".xlsx", ".xls"];

function isAcceptedFile(file: File): boolean {
  return ACCEPTED_EXTENSIONS.some((ext) =>
    file.name.toLowerCase().endsWith(ext),
  );
}

function pick(row: Record<string, string>, ...keys: string[]): string {
  const entries = Object.entries(row).map(
    ([key, value]) => [key.trim().toLowerCase(), value] as const,
  );
  for (const key of keys) {
    const found = entries.find(([name]) => name === key.toLowerCase());
    if (found && String(found[1]).trim() !== "") return String(found[1]).trim();
  }
  return "";
}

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

    try {
      const [rows, ingredients, units] = await Promise.all([
        parseInventoryFile(file),
        listIngredients(),
        listUnits(),
      ]);

      let imported = 0;
      let skipped = 0;
      const seen = new Set(
        currentData.map((item) => item.name.trim().toLowerCase()),
      );

      for (const row of rows) {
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
                item.name.trim().toLowerCase() === ingredientValue.toLowerCase(),
            );

        if (!ingredient) {
          throw new Error(
            `Unknown ingredient "${ingredientValue}" for ${pick(row, "name") || "a row"}`,
          );
        }

        const unitValue = pick(row, "unitId", "unit");
        const unit = /^\d+$/.test(unitValue)
          ? units.find((item) => item.id === Number(unitValue))
          : units.find(
              (item) =>
                item.abbreviation.toLowerCase() === unitValue.toLowerCase() ||
                item.name.toLowerCase() === unitValue.toLowerCase(),
            );

        const parsed = inventorySchema.parse({
          name: pick(row, "name"),
          price: pick(row, "price"),
          stock: pick(row, "stock"),
          ingredientId: ingredient.id,
          packageQuantity: pick(row, "packageQuantity", "quantity") || 1,
          unitId: unit?.id ?? ingredient.unitId,
        });

        const key = parsed.name.trim().toLowerCase();
        if (seen.has(key)) {
          skipped++;
          continue;
        }

        await createInventory(parsed);
        seen.add(key);
        imported++;
      }

      setOpen(false);
      setFile(null);
      void queryClient.invalidateQueries({ queryKey: ["inventory"] });
      void queryClient.invalidateQueries({ queryKey: ["ingredients"] });
      void queryClient.invalidateQueries({ queryKey: ["recipes"] });
      show({
        variant: "success",
        title: "Import completed",
        description: `${imported} presentation(s) imported, ${skipped} skipped (duplicate names).`,
      });
      onImportSuccess?.();
    } catch (err) {
      setError(
        getErrorMessage(err, "Error importing inventory. Check your file."),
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
