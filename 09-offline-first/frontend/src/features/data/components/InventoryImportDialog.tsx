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
import { listIngredients } from "@/features/ingredients";
import {
  listInventory,
  type CreateInventory,
} from "@/features/inventory";
import { listUnits } from "@/features/units";
import {
  createSupplier,
  listSuppliers,
} from "@/features/suppliers/api/suppliers.api";
import { SUPPLIERS_KEY } from "@/features/suppliers/hooks/keys";
import type {
  SupplierImportItem,
  SupplierImportOffer,
} from "@/features/suppliers/types/suppliers.types";

interface InventoryImportDialogProps {
  trigger?: ReactElement;
}

const FALLBACK_ERROR = "Error importing inventory. Check your file.";

/** Identity of an offer, used to skip the ones already in the catalog: the
 *  same supplier, ingredient, package and price is the same offer. */
const offerKey = (offer: {
  supplierId: number | string;
  ingredientId: number;
  packageQuantity: number;
  unitId: number;
  price: number;
}) =>
  [
    offer.supplierId,
    offer.ingredientId,
    offer.packageQuantity,
    offer.unitId,
    offer.price,
  ].join("|");

/**
 * Imports inventory.csv (the packages suppliers sell, matched to suppliers
 * and ingredients that already exist). Every row is validated before the
 * single POST, so a bad row never leaves a half-imported inventory behind.
 */
const InventoryImportDialog = ({ trigger }: InventoryImportDialogProps) => {
  const inputRef = useRef<HTMLInputElement>(null);
  const queryClient = useQueryClient();
  const [open, setOpen] = useState(false);
  const [file, setFile] = useState<File | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [dragging, setDragging] = useState(false);
  const { alert, show, hide } = useAlert();

  const reset = () => {
    setFile(null);
    setError(null);
  };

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
    if (!file || loading) return;

    setLoading(true);
    setError(null);

    try {
      const [offerRows, existing, ingredients, units, offers] =
        await Promise.all([
          parseTableFile(file),
          listSuppliers(),
          listIngredients(),
          listUnits(),
          listInventory(),
        ]);

      const supplierByName = new Map(
        existing.map((supplier) => [
          supplier.name.trim().toLowerCase(),
          supplier,
        ]),
      );
      const ingredientByName = new Map(
        ingredients.map((ingredient) => [
          ingredient.name.trim().toLowerCase(),
          ingredient,
        ]),
      );
      const unitById = new Map(units.map((unit) => [unit.id, unit]));
      const unitByAlias = new Map(
        units.flatMap((unit) => [
          [unit.abbreviation.trim().toLowerCase(), unit] as const,
          [unit.name.trim().toLowerCase(), unit] as const,
        ]),
      );
      const seenOffers = new Set(offers.map(offerKey));

      const pendingOffers: CreateInventory[] = [];
      let skipped = 0;

      offerRows.forEach((row, index) => {
        if (isBlankRow(row)) return;
        const label = `Row ${index + 1} (${file.name})`;

        const supplierName = pick(
          row,
          "supplier",
          "supplier_name",
          "supplierName",
        );
        const supplier = supplierByName.get(supplierName.trim().toLowerCase());
        if (!supplier) {
          throw rowError(
            label,
            `unknown supplier "${supplierName}" — import the suppliers first`,
          );
        }

        const ingredientName = pick(
          row,
          "ingredient",
          "ingredient_name",
          "ingredientName",
        );
        const ingredient = ingredientByName.get(
          ingredientName.trim().toLowerCase(),
        );
        if (!ingredient) {
          throw rowError(
            label,
            `unknown ingredient "${ingredientName}" — import the ingredients first`,
          );
        }

        const packageQuantity = Number(
          pick(row, "package_quantity", "packageQuantity", "quantity"),
        );
        if (!Number.isFinite(packageQuantity) || packageQuantity <= 0) {
          throw rowError(label, "package_quantity must be > 0");
        }

        const price = Number(pick(row, "price"));
        if (!Number.isFinite(price) || price < 0) {
          throw rowError(label, "price must be >= 0");
        }

        // The package unit arrives as an id or a name/abbreviation ("kg",
        // "Kilogram"); absent, it falls back to the ingredient's own unit.
        const unitValue = pick(row, "unit", "unitId");
        const unit = /^\d+$/.test(unitValue)
          ? unitById.get(Number(unitValue))
          : unitByAlias.get(unitValue.toLowerCase());
        if (unitValue && !unit) {
          throw rowError(label, `unknown unit "${unitValue}"`);
        }
        const resolvedUnit = unit ?? ingredient.unit;
        if (resolvedUnit.unitType !== ingredient.unit.unitType) {
          throw rowError(
            label,
            `"${resolvedUnit.abbreviation}" is not compatible with ${ingredient.name}`,
          );
        }

        const key = offerKey({
          supplierId: supplier.id,
          ingredientId: ingredient.id,
          packageQuantity,
          unitId: resolvedUnit.id,
          price,
        });
        if (seenOffers.has(key)) {
          skipped++;
          return;
        }
        seenOffers.add(key);

        pendingOffers.push({
          supplierId: supplier.id,
          ingredientId: ingredient.id,
          packageQuantity,
          unitId: resolvedUnit.id,
          price,
        });
      });

      // Group by supplier: the supplier endpoint writes every offer of one
      // supplier in a single transaction.
      const itemBySupplier = new Map<number, SupplierImportItem>();
      const values: SupplierImportItem[] = [];
      for (const offer of pendingOffers) {
        let item = itemBySupplier.get(offer.supplierId);
        if (!item) {
          item = { id: offer.supplierId, offers: [] };
          itemBySupplier.set(offer.supplierId, item);
          values.push(item);
        }
        const offerPayload: SupplierImportOffer = {
          ingredientId: offer.ingredientId,
          packageQuantity: offer.packageQuantity,
          unitId: offer.unitId ?? 0,
          price: offer.price,
        };
        (item.offers ??= []).push(offerPayload);
      }

      if (values.length > 0) {
        await createSupplier(values);
      }

      reset();
      show({
        variant: "success",
        title: "Import complete",
        description: `${pendingOffers.length} offer(s) imported, ${skipped} skipped (duplicates).`,
      });

      void queryClient.invalidateQueries({ queryKey: SUPPLIERS_KEY });
      void queryClient.invalidateQueries({ queryKey: ["inventory"] });
      // A new offer can become the cheapest one, which reprices the
      // ingredients, recipes and products built from it.
      void queryClient.invalidateQueries({ queryKey: ["ingredients"] });
      void queryClient.invalidateQueries({ queryKey: ["products"] });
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

export default InventoryImportDialog;
