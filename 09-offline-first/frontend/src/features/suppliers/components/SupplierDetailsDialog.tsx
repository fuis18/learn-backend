import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Separator } from "@/components/ui/separator";
import DetailsDialog from "@/components/DetailsDialog";
import ErrorState from "@/components/ErrorState";
import { CURRENCY_FORMATTERS } from "@/config";
import { getErrorMessage } from "@/lib/errors";
import { toPeruDay, toPeruTime } from "@/lib/date";
// Deep import on purpose: the inventory barrel re-exports the page, which
// imports this feature's hooks — going through it would close a cycle.
import { listInventory } from "@/features/inventory/api/inventory.api";
import { useSupplier } from "../hooks/useSuppliers";
import type { Supplier } from "../types/suppliers.types";

const money = CURRENCY_FORMATTERS.USD;

interface SupplierDetailsDialogProps {
  supplier: Supplier;
}

/**
 * Read-only view of a supplier: contact data, how many inventory
 * presentations reference it and the list of those presentations (the
 * inventory list filtered client-side by supplierId).
 */
const SupplierDetailsDialog = ({ supplier }: SupplierDetailsDialogProps) => {
  const [open, setOpen] = useState(false);

  const detail = useSupplier(supplier.id, open);
  const inventory = useQuery({
    queryKey: ["inventory"],
    queryFn: listInventory,
    staleTime: 30_000,
    enabled: open,
  });

  const items = (inventory.data ?? []).filter(
    (item) => item.supplierId === supplier.id,
  );
  const created = new Date(supplier.created_at);
  const itemCount = detail.data?.itemCount ?? items.length;

  return (
    <>
      <button
        type="button"
        className="text-primary hover:text-primary/80"
        onClick={() => setOpen(true)}
      >
        View
      </button>

      <DetailsDialog
        open={open}
        onOpenChange={setOpen}
        title="Supplier details"
        className="max-w-lg sm:max-w-lg"
      >
        <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-2 text-sm">
          <dt className="text-muted-foreground">Name</dt>
          <dd className="font-medium">{supplier.name}</dd>

          <dt className="text-muted-foreground">Contact email</dt>
          <dd className="break-all">{supplier.contact_email}</dd>

          <dt className="text-muted-foreground">Phone</dt>
          <dd>{supplier.phone || "—"}</dd>

          <dt className="text-muted-foreground">Created at</dt>
          <dd>
            {toPeruDay(created)} {toPeruTime(created)}
          </dd>

          <dt className="text-muted-foreground">Inventory items</dt>
          <dd className="tabular-nums">{itemCount}</dd>
        </dl>

        <Separator />

        <div className="space-y-2">
          <h3 className="text-sm font-medium text-muted-foreground">
            Linked inventory
          </h3>

          {inventory.isLoading ? (
            <p className="text-sm text-muted-foreground">Loading…</p>
          ) : inventory.isError ? (
            <ErrorState
              variant="inline"
              title="Couldn't load inventory"
              description={getErrorMessage(
                inventory.error,
                "The linked inventory could not be loaded",
              )}
              onRetry={() => void inventory.refetch()}
              retrying={inventory.isFetching}
            />
          ) : items.length === 0 ? (
            <p className="text-sm text-muted-foreground">
              No inventory presentations linked yet.
            </p>
          ) : (
            <ul className="divide-y">
              {items.map((item) => (
                <li
                  key={item.id}
                  className="flex items-center justify-between gap-3 py-2 text-sm"
                >
                  <div className="min-w-0">
                    <p className="truncate font-medium">{item.name}</p>
                    <p className="text-xs text-muted-foreground">
                      {item.packageQuantity} {item.unit.abbreviation} ·{" "}
                      {item.stock} in stock
                    </p>
                  </div>
                  <span className="tabular-nums">
                    {money.format(item.price)}
                  </span>
                </li>
              ))}
            </ul>
          )}
        </div>
      </DetailsDialog>
    </>
  );
};

export default SupplierDetailsDialog;
