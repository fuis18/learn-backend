import { saveFileAs } from "@/lib/saveFile";
import { listInventory } from "@/features/inventory";
import { listSuppliers } from "../api/suppliers.api";

type Supplier = Awaited<ReturnType<typeof listSuppliers>>[number];
type Offer = Awaited<ReturnType<typeof listInventory>>[number];

// The columns mirror the layout of the fixtures in the repo root
// (suppliers.csv and inventory.csv), so an exported pair and a committed
// one are interchangeable. The import reads what it needs and skips the
// rest: id, unit_type and price_per_primary_unit are for the human
// reading the file.
const SUPPLIER_COLUMNS = ["name", "contact_email", "phone"] as const;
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

const toSupplierRow = (supplier: Supplier) => ({
  name: supplier.name,
  contact_email: supplier.contact_email,
  phone: supplier.phone,
});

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
 * Exports the two files the import dialog takes back: the supplier
 * catalog and the offers those suppliers sell. Both formats download the
 * pair (like the products export does for products and their lines), so
 * what this page shows can be moved to another environment as-is.
 */
export async function exportSuppliersCsv(): Promise<string | null> {
  const [suppliers, offers, { default: Papa }] = await Promise.all([
    listSuppliers(),
    listInventory(),
    import("papaparse"),
  ]);

  const suppliersCsv = Papa.unparse(suppliers.map(toSupplierRow), {
    columns: [...SUPPLIER_COLUMNS],
  });
  const offersCsv = Papa.unparse(offers.map(toOfferRow), {
    columns: [...OFFER_COLUMNS],
  });

  const csvFilter = [{ name: "CSV", extensions: ["csv"] }];

  const name1 = await saveFileAs({
    defaultName: "suppliers.csv",
    filters: csvFilter,
    content: new TextEncoder().encode(suppliersCsv),
  });

  const name2 = await saveFileAs({
    defaultName: "inventory.csv",
    filters: csvFilter,
    content: new TextEncoder().encode(offersCsv),
  });

  const saved = [name1, name2].filter(Boolean);
  return saved.length ? saved.join(" + ") : null;
}

export async function exportSuppliersExcel(): Promise<string | null> {
  const [suppliers, offers, XLSX] = await Promise.all([
    listSuppliers(),
    listInventory(),
    import("xlsx"),
  ]);

  const build = (
    rows: Record<string, unknown>[],
    header: readonly string[],
    sheetName: string,
  ) => {
    const workbook = XLSX.utils.book_new();
    XLSX.utils.book_append_sheet(
      workbook,
      XLSX.utils.json_to_sheet(rows, { header: [...header] }),
      sheetName,
    );
    return XLSX.write(workbook, { bookType: "xlsx", type: "array" });
  };

  // One workbook per file: each of the import's two inputs is read as a
  // single table (the first sheet), so the pair round-trips as two
  // separate workbooks instead of one book with two sheets.
  const suppliersBuffer = build(
    suppliers.map(toSupplierRow),
    SUPPLIER_COLUMNS,
    "Suppliers",
  );
  const offersBuffer = build(
    offers.map(toOfferRow),
    OFFER_COLUMNS,
    "Inventory",
  );

  const excelFilter = [{ name: "Excel", extensions: ["xlsx"] }];

  const name1 = await saveFileAs({
    defaultName: "suppliers.xlsx",
    filters: excelFilter,
    content: new Uint8Array(suppliersBuffer),
  });

  const name2 = await saveFileAs({
    defaultName: "inventory.xlsx",
    filters: excelFilter,
    content: new Uint8Array(offersBuffer),
  });

  const saved = [name1, name2].filter(Boolean);
  return saved.length ? saved.join(" + ") : null;
}
