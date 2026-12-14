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
import { listRecipes } from "@/features/recipes/api/recipes.api";
import { listIngredients } from "@/features/ingredients/api/ingredients.api";
import type { Product } from "../types/products.types";
import { createProduct } from "../api/products.api";
import {
  parseProductsCsvFiles,
  parseProductsWorkbook,
} from "../utils/parseProductsFile";
import { buildProductImports } from "../utils/importProducts";
import { formatImportError, getFileExtension } from "@/lib/importFile";

interface ProductImportDialogProps {
  trigger?: ReactElement;
  currentData: Product[];
  onImportSuccess?: () => void;
}

type ImportMode = "excel" | "csv";

const FALLBACK_ERROR = "Error importing products. Check your file.";

const FORMAT_OPTIONS: { value: ImportMode; label: string; description: string }[] =
  [
    {
      value: "excel",
      label: "Excel",
      description: "One workbook (.xlsx): Products + ProductItems sheets",
    },
    {
      value: "csv",
      label: "CSV",
      description: "Two files: products.csv + products_items.csv",
    },
  ];

const ProductImportDialog = ({
  trigger,
  currentData,
  onImportSuccess,
}: ProductImportDialogProps) => {
  const inputRef = useRef<HTMLInputElement>(null);
  const queryClient = useQueryClient();
  const [open, setOpen] = useState(false);
  const [mode, setMode] = useState<ImportMode>("excel");
  const [excelFile, setExcelFile] = useState<File | null>(null);
  const [productsFile, setProductsFile] = useState<File | null>(null);
  const [itemsFile, setItemsFile] = useState<File | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [dragging, setDragging] = useState(false);
  const { alert, show, hide } = useAlert();

  const reset = () => {
    setExcelFile(null);
    setProductsFile(null);
    setItemsFile(null);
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
    mode === "excel" ? excelFile !== null : productsFile && itemsFile;

  const handleImport = async () => {
    if (!ready || loading) return;

    setLoading(true);
    setError(null);

    // Everything is parsed, resolved and validated before the first POST so a
    // bad row never leaves a half-imported catalog behind.
    let created = 0;

    try {
      const rows =
        mode === "excel"
          ? await parseProductsWorkbook(excelFile as File)
          : await parseProductsCsvFiles({
              products: productsFile as File,
              items: itemsFile as File,
            });

      const [recipes, ingredients] = await Promise.all([
        listRecipes(),
        listIngredients(),
      ]);

      const { pending, skipped } = buildProductImports(rows, {
        currentData,
        recipes,
        ingredients,
        labels:
          mode === "excel"
            ? { products: "Products sheet", items: "ProductItems sheet" }
            : {
                products: (productsFile as File).name,
                items: (itemsFile as File).name,
              },
      });

      for (const product of pending) {
        await createProduct(product);
        created++;
      }

      setOpen(false);
      reset();
      void queryClient.invalidateQueries({ queryKey: ["products"] });
      show({
        variant: "success",
        title: "Import completed",
        description: `${created} product(s) imported, ${skipped} skipped (duplicates).`,
      });
      onImportSuccess?.();
    } catch (err) {
      console.error(err);
      const message = formatImportError(err, FALLBACK_ERROR);
      setError(
        created > 0
          ? `${message} ${created} product(s) were already created; import again to add the rest (duplicates are skipped).`
          : message,
      );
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
            <DialogTitle>Import products</DialogTitle>
          </DialogHeader>

          <div
            className="flex flex-col gap-2"
            role="radiogroup"
            aria-label="Import products format"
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
                    name="products-import-format"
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
                htmlFor="product-file-input"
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
                id="product-file-input"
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
                <Label htmlFor="products-csv-input">Products file</Label>
                <Input
                  id="products-csv-input"
                  type="file"
                  accept=".csv"
                  onChange={(e) => {
                    const selected = e.target.files?.[0];
                    if (selected) selectCsvFile(selected, setProductsFile);
                  }}
                />
                {productsFile && (
                  <p className="text-xs text-success">{productsFile.name}</p>
                )}
              </div>

              <div className="flex flex-col gap-1">
                <Label htmlFor="items-csv-input">Items file</Label>
                <Input
                  id="items-csv-input"
                  type="file"
                  accept=".csv"
                  onChange={(e) => {
                    const selected = e.target.files?.[0];
                    if (selected) selectCsvFile(selected, setItemsFile);
                  }}
                />
                {itemsFile && (
                  <p className="text-xs text-success">{itemsFile.name}</p>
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

export default ProductImportDialog;
