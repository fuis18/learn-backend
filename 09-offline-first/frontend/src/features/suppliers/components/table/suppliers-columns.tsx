import { createColumnHelper } from "@tanstack/react-table";
import { ChevronDown } from "lucide-react";
import { toPeruDay, toPeruTime } from "@/lib/date";
import type { Supplier } from "../../types/suppliers.types";
import type { SuppliersFeatures } from "./suppliers-features";
import SupplierDialog from "../SupplierDialog";
import SupplierDeleteRow from "../SupplierDeleteRow";

const columnHelper = createColumnHelper<SuppliersFeatures, Supplier>();

export const suppliersColumns = columnHelper.columns([
  columnHelper.display({
    id: "expander",
    header: "",
    enableSorting: false,
    cell: (info) => {
      const row = info.row;
      const open = row.getIsExpanded();

      return (
        <button
          type="button"
          aria-expanded={open}
          aria-controls={`supplier-presentations-${row.id}`}
          aria-label={open ? "Hide presentations" : "Show presentations"}
          onClick={row.getToggleExpandedHandler()}
          className="flex size-6 items-center justify-center rounded-md text-muted-foreground hover:bg-muted hover:text-foreground"
        >
          <ChevronDown
            className={`size-4 transition-transform ${open ? "rotate-180" : ""}`}
          />
        </button>
      );
    },
  }),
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
        <SupplierDialog supplier={info.row.original} />
        <SupplierDeleteRow supplier={info.row.original} />
      </div>
    ),
  }),
]);
