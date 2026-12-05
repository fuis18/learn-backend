import { createColumnHelper } from "@tanstack/react-table";
import { toPeruDay, toPeruTime } from "@/lib/date";
import type { Supplier } from "../../types/suppliers.types";
import type { SuppliersFeatures } from "./suppliers-features";
import SupplierDetailsDialog from "../SupplierDetailsDialog";
import SupplierDialog from "../SupplierDialog";
import SupplierDeleteRow from "../SupplierDeleteRow";

const columnHelper = createColumnHelper<SuppliersFeatures, Supplier>();

export const suppliersColumns = columnHelper.columns([
  columnHelper.accessor("name", {
    header: "Name",
  }),
  columnHelper.accessor("contact_email", {
    header: "Contact email",
  }),
  columnHelper.accessor("phone", {
    header: "Phone",
    cell: (info) => info.getValue() || "—",
  }),
  columnHelper.display({
    id: "created",
    header: "Created at",
    cell: (info) => {
      const created = new Date(info.row.original.created_at);
      return `${toPeruDay(created)} ${toPeruTime(created)}`;
    },
  }),
  columnHelper.display({
    id: "actions",
    header: "Action",
    cell: (info) => (
      <div className="flex gap-2">
        <SupplierDetailsDialog supplier={info.row.original} />
        <SupplierDialog supplier={info.row.original} />
        <SupplierDeleteRow supplier={info.row.original} />
      </div>
    ),
  }),
]);
