import { saveFileAs } from "@/lib/saveFile";
import { listSuppliers } from "../api/suppliers.api";

type Supplier = Awaited<ReturnType<typeof listSuppliers>>[number];

// The columns mirror the layout of the fixture in the repo root
// (suppliers.csv), so an exported file and a committed one are
// interchangeable. The import reads what it needs and skips the rest.
const SUPPLIER_COLUMNS = ["name", "contact_email", "phone"] as const;

const toSupplierRow = (supplier: Supplier) => ({
  name: supplier.name,
  contact_email: supplier.contact_email,
  phone: supplier.phone,
});

/** Exports the supplier catalog (suppliers.csv). */
export async function exportSuppliersCsv(): Promise<string | null> {
  const [suppliers, { default: Papa }] = await Promise.all([
    listSuppliers(),
    import("papaparse"),
  ]);

  const suppliersCsv = Papa.unparse(suppliers.map(toSupplierRow), {
    columns: [...SUPPLIER_COLUMNS],
  });

  return saveFileAs({
    defaultName: "suppliers.csv",
    filters: [{ name: "CSV", extensions: ["csv"] }],
    content: new TextEncoder().encode(suppliersCsv),
  });
}

export async function exportSuppliersExcel(): Promise<string | null> {
  const [suppliers, XLSX] = await Promise.all([
    listSuppliers(),
    import("xlsx"),
  ]);

  const workbook = XLSX.utils.book_new();
  XLSX.utils.book_append_sheet(
    workbook,
    XLSX.utils.json_to_sheet(suppliers.map(toSupplierRow), {
      header: [...SUPPLIER_COLUMNS],
    }),
    "Suppliers",
  );
  const buffer = XLSX.write(workbook, { bookType: "xlsx", type: "array" });

  return saveFileAs({
    defaultName: "suppliers.xlsx",
    filters: [{ name: "Excel", extensions: ["xlsx"] }],
    content: new Uint8Array(buffer),
  });
}
