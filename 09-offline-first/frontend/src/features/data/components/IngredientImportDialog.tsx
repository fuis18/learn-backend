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
import { listUnits } from "@/features/units";
import type {
  CreateIngredient,
  Ingredient,
} from "@/features/ingredients/types/ingredients.types";
import { ingredientSchema } from "@/features/ingredients/types/ingredients.types";
import { createIngredient } from "@/features/ingredients/api/ingredients.api";
import { parseIngredientsFile } from "@/features/ingredients/utils/parseIngredientsFile";
import {
  formatImportError,
  isAcceptedFile,
  isBlankRow,
  pick,
  rowError,
} from "@/lib/importFile";

interface IngredientImportDialogProps {
  trigger?: ReactElement;
  currentData: Ingredient[];
  onImportSuccess?: () => void;
}

const FALLBACK_ERROR = "Error importing ingredients. Check your file.";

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

    // Rows are validated and resolved first; every new ingredient then
    // travels in a single request so a bad row never leaves a half-imported
    // catalog behind in the database.
    try {
      const [rows, units] = await Promise.all([
        parseIngredientsFile(file),
        listUnits(),
      ]);

      const seen = new Set(
        currentData.map((item) => item.name.trim().toLowerCase()),
      );
      const pending: CreateIngredient[] = [];
      let skipped = 0;

      rows.forEach((row, index) => {
        if (isBlankRow(row)) return;
        const label = `Row ${index + 1} (${file.name})`;
        const name = pick(row, "name");

        // The unit can arrive as an id (unitId), as an abbreviation or name
        // (g, ml, Gram...), or as a unit type (MASS, VOLUME, UNITS), in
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
          throw rowError(
            label,
            `unknown unit "${unitValue || typeValue}" for ${name || "this row"}`,
          );
        }

        // Ingredients are always defined in the primary unit of their type:
        // every other unit of the type (kg, lb, cup...) is for purchase
        // offers and recipe lines.
        if (!unit.isPrimary) {
          throw rowError(
            label,
            `"${unit.abbreviation}" is not a primary unit. Ingredients are created in the base unit of their type (g, ml, unit).`,
          );
        }

        // An absent or empty stock column means "starts empty": the stock
        // of an imported ingredient is a starting point, not a total.
        const stock = Number(pick(row, "stock")) || 0;

        const parsed = ingredientSchema.safeParse({
          name,
          stock,
          unitId: unit.id,
        });
        if (!parsed.success) {
          throw rowError(
            label,
            formatImportError(parsed.error, "invalid row"),
          );
        }

        const key = parsed.data.name.trim().toLowerCase();
        if (seen.has(key)) {
          skipped++;
          return;
        }

        seen.add(key);
        pending.push(parsed.data);
      });

      const result =
        pending.length > 0
          ? await createIngredient(pending)
          : { imported: 0, skipped };

      setOpen(false);
      setFile(null);
      void queryClient.invalidateQueries({ queryKey: ["ingredients"] });
      void queryClient.invalidateQueries({ queryKey: ["inventory"] });
      void queryClient.invalidateQueries({ queryKey: ["recipes"] });
      void queryClient.invalidateQueries({ queryKey: ["products"] });
      show({
        variant: "success",
        title: "Import completed",
        description: `${result.imported} ingredient(s) imported, ${skipped} skipped (duplicate names).`,
      });
      onImportSuccess?.();
    } catch (err) {
      console.error(err);
      setError(formatImportError(err, FALLBACK_ERROR));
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
