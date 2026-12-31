import {
  saveDatasetsAsCsv,
  saveDatasetsAsExcel,
  type ExportDataset,
} from "@/lib/exportDataset";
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

/** Builds the suppliers dataset (one sheet / one CSV file). */
export async function buildSuppliersDatasets(): Promise<ExportDataset[]> {
  const suppliers = await listSuppliers();
  return [
    {
      sheetName: "Suppliers",
      fileName: "suppliers.csv",
      columns: [...SUPPLIER_COLUMNS],
      rows: suppliers.map(toSupplierRow),
    },
  ];
}

/** Exports the supplier catalog (suppliers.csv). */
export async function exportSuppliersCsv(): Promise<string | null> {
  return saveDatasetsAsCsv(await buildSuppliersDatasets());
}

export async function exportSuppliersExcel(): Promise<string | null> {
  return saveDatasetsAsExcel(
    await buildSuppliersDatasets(),
    "suppliers.xlsx",
  );
}
