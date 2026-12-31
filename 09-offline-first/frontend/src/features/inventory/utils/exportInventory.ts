import {
  saveDatasetsAsCsv,
  saveDatasetsAsExcel,
  type ExportDataset,
} from "@/lib/exportDataset";
import { listInventory } from "../api/inventory.api";

type Offer = Awaited<ReturnType<typeof listInventory>>[number];

// The columns mirror the layout of the fixture in the repo root
// (inventory.csv), so an exported file and a committed one are
// interchangeable. The import reads what it needs and skips the rest: id,
// unit_type and price_per_primary_unit are for the human reading the file.
const OFFER_COLUMNS = [
  "id",
  "supplier",
  "ingredient",
  "unit_type",
  "package_quantity",
  "unit",
  "price",
  "price_per_primary_unit",
] as const;

const toOfferRow = (offer: Offer) => ({
  id: offer.id,
  supplier: offer.supplier.name,
  ingredient: offer.ingredient.name,
  unit_type: offer.unit.unitType,
  package_quantity: offer.packageQuantity,
  unit: offer.unit.abbreviation,
  price: offer.price,
  // One base unit of the offer's unit type: price / (package_quantity *
  // base_multiplier), the same number the ingredient price view derives.
  price_per_primary_unit:
    offer.price / (offer.packageQuantity * offer.unit.baseMultiplier),
});

/** Builds the inventory dataset (one sheet / one CSV file). */
export async function buildInventoryDatasets(): Promise<ExportDataset[]> {
  const offers = await listInventory();
  return [
    {
      sheetName: "Inventory",
      fileName: "inventory.csv",
      columns: [...OFFER_COLUMNS],
      rows: offers.map(toOfferRow),
    },
  ];
}

/**
 * Exports the purchase offers (inventory.csv), the file the inventory
 * import dialog takes back.
 */
export async function exportInventoryCsv(): Promise<string | null> {
  return saveDatasetsAsCsv(await buildInventoryDatasets());
}

export async function exportInventoryExcel(): Promise<string | null> {
  return saveDatasetsAsExcel(
    await buildInventoryDatasets(),
    "inventory.xlsx",
  );
}
