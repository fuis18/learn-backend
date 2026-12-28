import { saveFileAs } from "@/lib/saveFile";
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

/**
 * Exports the purchase offers (inventory.csv), the file the inventory
 * import dialog takes back.
 */
export async function exportInventoryCsv(): Promise<string | null> {
  const [offers, { default: Papa }] = await Promise.all([
    listInventory(),
    import("papaparse"),
  ]);

  const offersCsv = Papa.unparse(offers.map(toOfferRow), {
    columns: [...OFFER_COLUMNS],
  });

  return saveFileAs({
    defaultName: "inventory.csv",
    filters: [{ name: "CSV", extensions: ["csv"] }],
    content: new TextEncoder().encode(offersCsv),
  });
}

export async function exportInventoryExcel(): Promise<string | null> {
  const [offers, XLSX] = await Promise.all([
    listInventory(),
    import("xlsx"),
  ]);

  const workbook = XLSX.utils.book_new();
  XLSX.utils.book_append_sheet(
    workbook,
    XLSX.utils.json_to_sheet(offers.map(toOfferRow), {
      header: [...OFFER_COLUMNS],
    }),
    "Inventory",
  );
  const buffer = XLSX.write(workbook, { bookType: "xlsx", type: "array" });

  return saveFileAs({
    defaultName: "inventory.xlsx",
    filters: [{ name: "Excel", extensions: ["xlsx"] }],
    content: new Uint8Array(buffer),
  });
}
