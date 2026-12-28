import { useRef, useState } from "react";
import type { ReactElement } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { cn } from "cn";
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
import type { Inventory } from "@/features/inventory/types/inventory.types";
import type {
  Ingredient,
  IngredientImportItem,
} from "../types/ingredients.types";
import { importIngredients } from "../api/ingredients.api";
import {
  parseCatalogCsvFiles,
  parseCatalogWorkbook,
} from "../utils/parseCatalogFile";
import { buildCatalogImports } from "../utils/importCatalog";
import {
  formatImportError,
  getFileExtension,
} from "@/lib/importFile";

interface IngredientImportDialogProps {
  trigger?: ReactElement;
  currentData: Ingredient[];
  /** The presentations catalog, so a presentation already there is skipped. */
  inventory?: Inventory[];
  onImportSuccess?: () => void;
}

type ImportMode = "excel" | "csv";

const FALLBACK_ERROR = "Error importing the catalog. Check your file.";

const FORMAT_OPTIONS: { value: ImportMode; label: string; description: string }[] =
  [
    {
      value: "excel",
      label: "Excel",
      description: "One workbook (.xlsx): Ingredients + Inventory sheets",
    },
    {
      value: "csv",
      label: "CSV",
      description: "Two files: ingredients.csv + inventory.csv",
    },
  ];

const IngredientImportDialog = ({
  trigger,
  currentData,
  inventory = [],
  onImportSuccess,
}: IngredientImportDialogProps) => {
  const inputRef = useRef<HTMLInputElement>(null);
  const queryClient = useQueryClient();
  const [open, setOpen] = useState(false);
  const [mode, setMode] = useState<ImportMode>("excel");
  const [excelFile, setExcelFile] = useState<File | null>(null);
  const [ingredientsFile, setIngredientsFile] = useState<File | null>(null);
  const [inventoryFile, setInventoryFile] = useState<File | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [dragging, setDragging] = useState(false);
  const { alert, show, hide } = useAlert();

  const reset = () => {
    setExcelFile(null);
    setIngredientsFile(null);
    setInventoryFile(null);
    setError(null);
  };

  const selectExcelFile = (f: File) => {
    if (![".xlsx", ".xls"].includes(getFileExtension(f.name))) {
      setError("Unsupported format. Use .xlsx or .xls");
      return;
    }
    setError(null);
    setExcelFile(f);
  };

  const selectCsvFile = (
    f: File,
    setter: React.Dispatch<React.SetStateAction<File | null>>,
  ) => {
    if (getFileExtension(f.name) !== ".csv") {
      setError("Unsupported format. Use .csv");
      return;
    }
    setError(null);
    setter(f);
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
    if (dropped) selectExcelFile(dropped);
  };

  const ready =
    mode === "excel" ? excelFile !== null : ingredientsFile && inventoryFile;

  const handleImport = async () => {
    if (!ready || loading) return;

    setLoading(true);
    setError(null);

    // Everything is parsed, resolved and validated before the single request
    // so a bad row never sends a half-imported catalog.
    try {
      const rows =
        mode === "excel"
          ? await parseCatalogWorkbook(excelFile as File)
          : await parseCatalogCsvFiles({
              ingredients: ingredientsFile as File,
              inventory: inventoryFile as File,
            });

      const units = await listUnits();

      const {
        pendingIngredients,
        pendingPresentations,
        skippedIngredients,
        skippedPresentations,
      } = buildCatalogImports(rows, {
        currentIngredients: currentData,
        currentInventory: inventory,
        units,
        labels:
          mode === "excel"
            ? { ingredients: "Ingredients sheet", inventory: "Inventory sheet" }
            : {
                ingredients: (ingredientsFile as File).name,
                inventory: (inventoryFile as File).name,
              },
      });

      // One row per new ingredient plus one row per existing ingredient that
      // receives presentations. Everything travels in a single POST.
      const values: IngredientImportItem[] = [];
      const byName = new Map<string, IngredientImportItem>();
      const byId = new Map<number, IngredientImportItem>();

      for (const ingredient of pendingIngredients) {
        const item: IngredientImportItem = {
          name: ingredient.name,
          stock: ingredient.stock,
          unitId: ingredient.unitId,
        };
        byName.set(ingredient.name.trim().toLowerCase(), item);
        values.push(item);
      }

      for (const presentation of pendingPresentations) {
        const nested = {
          price: presentation.price,
          packageQuantity: presentation.packageQuantity,
          unitId: presentation.unitId,
        };
        if (presentation.target.kind === "existing") {
          let item = byId.get(presentation.target.id);
          if (!item) {
            item = { id: presentation.target.id };
            byId.set(presentation.target.id, item);
            values.push(item);
          }
          (item.presentations ??= []).push(nested);
          continue;
        }
        const item = byName.get(presentation.target.name);
        if (!item) {
          throw new Error(`unknown ingredient "${presentation.target.name}"`);
        }
        (item.presentations ??= []).push(nested);
      }

      const result = await importIngredients(values);
      const skipped = skippedIngredients + skippedPresentations;

      setOpen(false);
      reset();
      void queryClient.invalidateQueries({ queryKey: ["ingredients"] });
      void queryClient.invalidateQueries({ queryKey: ["inventory"] });
      void queryClient.invalidateQueries({ queryKey: ["recipes"] });
      // A new presentation may become the cheapest one, which reprices the
      // recipes and the products that use the ingredient.
      void queryClient.invalidateQueries({ queryKey: ["products"] });
      show({
        variant: "success",
        title: "Import completed",
        description: `${result.imported} item(s) imported, ${skipped} skipped (duplicates).`,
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
            <DialogTitle>Import ingredients</DialogTitle>
          </DialogHeader>

          <div
            className="flex flex-col gap-2"
            role="radiogroup"
            aria-label="Import ingredients format"
          >
            {FORMAT_OPTIONS.map((option) => {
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
                    name="ingredients-import-format"
                    value={option.value}
                    checked={selected}
                    onChange={() => {
                      setMode(option.value);
                      setError(null);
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
                  Drag an Excel file here
                </span>
              </Label>

              <Input
                ref={inputRef}
                id="ingredient-file-input"
                type="file"
                accept=".xlsx,.xls"
                className="hidden"
                onChange={(e) => {
                  const selected = e.target.files?.[0];
                  if (selected) selectExcelFile(selected);
                }}
              />
              <Button
                variant="outline"
                className="w-full"
                onClick={() => inputRef.current?.click()}
              >
                Search the device
              </Button>

              {excelFile && (
                <p className="text-sm text-success">
                  Selected file: {excelFile.name}
                </p>
              )}
            </>
          ) : (
            <div className="flex flex-col gap-3">
              <div className="flex flex-col gap-1">
                <Label htmlFor="catalog-ingredients-input">
                  Ingredients file
                </Label>
                <Input
                  id="catalog-ingredients-input"
                  type="file"
                  accept=".csv"
                  onChange={(e) => {
                    const selected = e.target.files?.[0];
                    if (selected) selectCsvFile(selected, setIngredientsFile);
                  }}
                />
                {ingredientsFile && (
                  <p className="text-xs text-success">
                    {ingredientsFile.name}
                  </p>
                )}
              </div>

              <div className="flex flex-col gap-1">
                <Label htmlFor="catalog-inventory-input">
                  Inventory file
                </Label>
                <Input
                  id="catalog-inventory-input"
                  type="file"
                  accept=".csv"
                  onChange={(e) => {
                    const selected = e.target.files?.[0];
                    if (selected) selectCsvFile(selected, setInventoryFile);
                  }}
                />
                {inventoryFile && (
                  <p className="text-xs text-success">{inventoryFile.name}</p>
                )}
              </div>

              <p className="text-xs text-muted-foreground">
                Both files come from the same export. Import is enabled once
                the two are selected.
              </p>
            </div>
          )}

          {error && <p className="text-sm text-destructive">{error}</p>}

          <Button
            disabled={!ready || loading}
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
