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
import { listUnits } from "@/features/units";
import type { Ingredient } from "../types/ingredients.types";
import { ingredientSchema } from "../types/ingredients.types";
import { createIngredient } from "../api/ingredients.api";
import { parseIngredientsFile } from "../utils/parseIngredientsFile";

interface IngredientImportDialogProps {
  trigger?: ReactElement;
  currentData: Ingredient[];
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

const IngredientImportDialog = ({
  trigger,
  currentData,
  onImportSuccess,
}: IngredientImportDialogProps) => {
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
      const [rows, units] = await Promise.all([
        parseIngredientsFile(file),
        listUnits(),
      ]);

      let imported = 0;
      let skipped = 0;
      const seen = new Set(
        currentData.map((item) => item.name.trim().toLowerCase()),
      );

      for (const row of rows) {
        const name = pick(row, "name");

        // The unit can arrive as an id (unitId), as an abbreviation or name
        // (g, ml, Gramo...), or as a unit type (MASA, VOLUMEN, UNIDADES), in
        // which case the primary unit of that type is used.
        const unitValue = pick(
          row,
          "unitId",
          "unit",
          "primaryUnit",
          "primary_unit",
          "baseUnit",
          "base_unit",
        );
        const typeValue = pick(row, "unitType", "unit_type", "type");

        const unit = /^\d+$/.test(unitValue)
          ? units.find((item) => item.id === Number(unitValue))
          : units.find(
                (item) =>
                  item.abbreviation.toLowerCase() ===
                    unitValue.toLowerCase() ||
                  item.name.toLowerCase() === unitValue.toLowerCase(),
              ) ??
              units.find(
                (item) => item.unitType === typeValue && item.isPrimary,
              );

        if (!unit) {
          throw new Error(
            `Unknown unit "${unitValue || typeValue}" for ${name || "a row"}`,
          );
        }

        // Ingredients are always defined in the primary unit of their type:
        // every other unit of the type (kg, lb, taza...) is for inventory
        // presentations and recipe lines.
        if (!unit.isPrimary) {
          throw new Error(
            `"${unit.abbreviation}" is not a primary unit. Ingredients are created in the base unit of their type (g, ml, u).`,
          );
        }

        const parsed = ingredientSchema.parse({ name, unitId: unit.id });

        const key = parsed.name.trim().toLowerCase();
        if (seen.has(key)) {
          skipped++;
          continue;
        }

        await createIngredient(parsed);
        seen.add(key);
        imported++;
      }

      setOpen(false);
      setFile(null);
      void queryClient.invalidateQueries({ queryKey: ["ingredients"] });
      void queryClient.invalidateQueries({ queryKey: ["inventory"] });
      void queryClient.invalidateQueries({ queryKey: ["recipes"] });
      show({
        variant: "success",
        title: "Import completed",
        description: `${imported} ingredient(s) imported, ${skipped} skipped (duplicate names).`,
      });
      onImportSuccess?.();
    } catch (err) {
      setError(
        getErrorMessage(err, "Error importing ingredients. Check your file."),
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
            <DialogTitle>Import ingredients</DialogTitle>
          </DialogHeader>

          <Label
            htmlFor="ingredient-file-input"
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
            id="ingredient-file-input"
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

export default IngredientImportDialog;
