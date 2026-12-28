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
  getFileExtension,
  isBlankRow,
  parseTableFile,
  pick,
  rowError,
} from "@/lib/importFile";
import { listIngredients } from "@/features/ingredients";
import {
  createInventory,
  listInventory,
  type CreateInventory,
} from "@/features/inventory";
import { listUnits } from "@/features/units";
import { createSupplier, listSuppliers } from "../api/suppliers.api";
import { SUPPLIERS_KEY } from "../hooks/keys";
import { supplierSchema, type SupplierInput } from "../types/suppliers.types";

interface SuppliersImportDialogProps {
  trigger?: ReactElement;
}

const FALLBACK_ERROR = "Error importing suppliers. Check your file.";

/** Identity of an offer, used to skip the ones already in the catalog: the
 *  same supplier, ingredient, package and price is the same offer. */
const offerKey = (offer: {
  supplierId: number;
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
 * One dialog for the supplier import: suppliers.csv is required (the rows
 * of the supplier catalog) and inventory.csv is optional (the packages
 * those suppliers sell, matched to ingredients that already exist). Both
 * files are parsed and resolved before the first POST, so a bad row never
 * leaves a half-imported supplier list behind.
 */
const SuppliersImportDialog = ({ trigger }: SuppliersImportDialogProps) => {
  const inputRef = useRef<HTMLInputElement>(null);
  const queryClient = useQueryClient();
  const [open, setOpen] = useState(false);
  const [suppliersFile, setSuppliersFile] = useState<File | null>(null);
  const [offersFile, setOffersFile] = useState<File | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const { alert, show, hide } = useAlert();

  const reset = () => {
    setSuppliersFile(null);
    setOffersFile(null);
    setError(null);
  };

  const selectFile = (
    f: File,
    setter: React.Dispatch<React.SetStateAction<File | null>>,
  ) => {
    const ext = getFileExtension(f.name);
    if (ext !== ".csv" && ext !== ".xlsx" && ext !== ".xls") {
      setError("Unsupported format. Use .csv, .xlsx or .xls");
      return;
    }
    setError(null);
    setter(f);
  };

  const handleImport = async () => {
    if (!suppliersFile || loading) return;

    setLoading(true);
    setError(null);

    let createdSuppliers = 0;
    let createdOffers = 0;
    let skipped = 0;

    try {
      const [supplierRows, offerRows, existing, ingredients, units, offers] =
        await Promise.all([
          parseTableFile(suppliersFile),
          offersFile ? parseTableFile(offersFile) : Promise.resolve([]),
          listSuppliers(),
          listIngredients(),
          listUnits(),
          listInventory(),
        ]);

      // 1. Suppliers: validated first, duplicates of the catalog (and of
      //    this same file) skipped by name.
      const supplierByKey = new Map(
        existing.map((supplier) => [
          supplier.name.trim().toLowerCase(),
          supplier,
        ]),
      );
      const supplierKeys = new Set(supplierByKey.keys());
      const pendingSuppliers: { key: string; input: SupplierInput }[] = [];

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
        pendingSuppliers.push({ key, input: parsed.data });
      });

      // 2. Offers: every row resolves against the suppliers of this import
      //    and the ingredients already in the catalog (the ingredients page
      //    imports those). Nothing is written yet.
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

      // supplierKey is the (lowercased) name the supplier is resolved by:
      // the row is validated now, its id only exists after step 3.
      type PendingOffer = CreateInventory & { supplierKey: string };
      const pendingOffers: PendingOffer[] = [];

      offerRows.forEach((row, index) => {
        if (isBlankRow(row)) return;
        const label = `Row ${index + 1} (${offersFile?.name ?? "inventory"})`;

        const supplierName = pick(
          row,
          "supplier",
          "supplier_name",
          "supplierName",
        );
        const supplierKey = supplierName.trim().toLowerCase();
        if (!supplierKeys.has(supplierKey)) {
          throw rowError(label, `unknown supplier "${supplierName}"`);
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

        pendingOffers.push({
          supplierKey,
          supplierId: 0, // filled in once the suppliers have ids
          ingredientId: ingredient.id,
          packageQuantity,
          unitId: resolvedUnit.id,
          price,
        });
      });

      // 3. Suppliers first: an offer may point at one this import creates,
      //    and only the POST below gives it an id.
      const idByKey = new Map<string, number>(
        [...supplierByKey].map(([key, supplier]) => [key, Number(supplier.id)]),
      );
      for (const { key, input } of pendingSuppliers) {
        const created = await createSupplier(input);
        idByKey.set(key, Number(created.id));
        createdSuppliers++;
      }

      // 4. Offers, skipping the ones already in the catalog.
      for (const offer of pendingOffers) {
        const supplierId = idByKey.get(offer.supplierKey);
        if (supplierId === undefined) continue;

        const data: CreateInventory = {
          supplierId,
          ingredientId: offer.ingredientId,
          packageQuantity: offer.packageQuantity,
          unitId: offer.unitId,
          price: offer.price,
        };

        const key = offerKey({
          supplierId,
          ingredientId: data.ingredientId,
          packageQuantity: data.packageQuantity,
          unitId: data.unitId ?? 0,
          price: data.price,
        });
        if (seenOffers.has(key)) {
          skipped++;
          continue;
        }
        seenOffers.add(key);

        await createInventory(data);
        createdOffers++;
      }

      reset();
      show({
        variant: "success",
        title: "Import complete",
        description: `${createdSuppliers} supplier(s) and ${createdOffers} offer(s) imported, ${skipped} skipped (duplicates).`,
      });

      void queryClient.invalidateQueries({ queryKey: SUPPLIERS_KEY });
      void queryClient.invalidateQueries({ queryKey: ["inventory"] });
      // A new offer can become the cheapest one, which reprices the
      // ingredients, recipes and products built from it.
      void queryClient.invalidateQueries({ queryKey: ["ingredients"] });
      void queryClient.invalidateQueries({ queryKey: ["products"] });
    } catch (err) {
      console.error(err);
      const message = formatImportError(err, FALLBACK_ERROR);
      const created = createdSuppliers + createdOffers;
      setError(
        created > 0
          ? `${message} ${created} item(s) were already created; import again to add the rest (duplicates are skipped).`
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
            <DialogTitle>Import suppliers</DialogTitle>
          </DialogHeader>

          <div className="flex flex-col gap-3">
            <div className="flex flex-col gap-1">
              <Label htmlFor="suppliers-file-input">Suppliers file</Label>
              <Input
                ref={inputRef}
                id="suppliers-file-input"
                type="file"
                accept=".csv,.xlsx,.xls"
                onChange={(e) => {
                  const selected = e.target.files?.[0];
                  if (selected) selectFile(selected, setSuppliersFile);
                }}
              />
              {suppliersFile && (
                <p className="text-xs text-success">{suppliersFile.name}</p>
              )}
            </div>

            <div className="flex flex-col gap-1">
              <Label htmlFor="suppliers-offers-input">
                Inventory file (optional)
              </Label>
              <Input
                id="suppliers-offers-input"
                type="file"
                accept=".csv,.xlsx,.xls"
                onChange={(e) => {
                  const selected = e.target.files?.[0];
                  if (selected) selectFile(selected, setOffersFile);
                }}
              />
              {offersFile && (
                <p className="text-xs text-success">{offersFile.name}</p>
              )}
            </div>
          </div>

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
