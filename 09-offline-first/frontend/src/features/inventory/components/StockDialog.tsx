import { useState } from "react";
import { Controller, useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { useQueryClient } from "@tanstack/react-query";

import { Button } from "@/components/ui/button";
import FormDialog, { useFormDialog } from "@/components/FormDialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { getErrorMessage } from "@/lib/errors";
import { useUnits } from "@/features/units";

import {
  stockSchema,
  type Inventory,
  type StockFormInput,
  type StockFormValues,
} from "../types/inventory.types";

import { addInventoryStock } from "../api/inventory.api";
import StockQuoteSection, {
  CUSTOM_SUPPLIER,
  type SupplierChoice,
} from "./StockQuoteSection";

interface StockDialogProps {
  inventory: Inventory;
}

/**
 * StockDialog is the + Stock action of an inventory row. The quantity and
 * unit are typed in and the supplier quote below ranks every presentation
 * of the ingredient for them (packages it would take, total price, what
 * arrives, what is left over). "Custom" — no supplier, total 0 — is the
 * preselected row: the typed quantity is added as-is, for the gifted or
 * already-had stock. Picking a supplier instead adds what physically
 * arrives from it.
 */
const StockDialog = ({ inventory }: StockDialogProps) => (
  <FormDialog
    title={`Add stock: ${inventory.ingredient.name}`}
    // Wide enough for the supplier table's six columns to fit without
    // scrolling.
    className="max-w-2xl sm:max-w-2xl"
    trigger={
      <button type="button" className="text-success hover:text-success/80">
        + Stock
      </button>
    }
  >
    <StockForm inventory={inventory} />
  </FormDialog>
);

interface StockFormProps {
  inventory: Inventory;
}

const StockForm = ({ inventory }: StockFormProps) => {
  const { close, show } = useFormDialog();
  const queryClient = useQueryClient();
  const { units } = useUnits();

  const [loading, setLoading] = useState(false);
  const [choice, setChoice] = useState<SupplierChoice>(CUSTOM_SUPPLIER);

  const form = useForm<StockFormInput, unknown, StockFormValues>({
    resolver: zodResolver(stockSchema),
    defaultValues: {
      quantity: 1,
      unitId: inventory.unitId,
    },
  });

  // Any unit compatible with the ingredient's type: the stock is stored in
  // the ingredient's own unit and the backend converts the addition.
  const unitOptions = units
    .filter((unit) => unit.unitType === inventory.unit.unitType)
    .map((unit) => ({
      value: unit.id,
      label: `${unit.name} (${unit.abbreviation})`,
    }));

  const quantity = form.watch("quantity");
  const unitId = form.watch("unitId");
  const selectedUnit = units.find((unit) => unit.id === Number(unitId));

  const invalidate = () => {
    void queryClient.invalidateQueries({ queryKey: ["inventory"] });
  };

  const onSubmit = async (data: StockFormValues) => {
    const parsed = stockSchema.parse(data);
    setLoading(true);
    try {
      if (choice.type === "supplier") {
        const { candidate } = choice;
        // What physically arrives (packages × package size), already in
        // the ingredient's own unit — no unitId means "the ingredient's".
        const updated = await addInventoryStock(inventory.id, {
          quantity: candidate.amount,
        });
        show({
          variant: "success",
          title: "Stock added",
          description: `+${candidate.amount} ${updated.unit.abbreviation} of ${updated.ingredient.name} from ${candidate.supplier.name}.`,
        });
      } else {
        await addInventoryStock(inventory.id, {
          quantity: parsed.quantity,
          unitId: parsed.unitId,
        });
        show({
          variant: "success",
          title: "Stock added",
          description: `+${parsed.quantity} ${selectedUnit?.abbreviation ?? inventory.unit.abbreviation} of ${inventory.ingredient.name}.`,
        });
      }

      close();
      invalidate();
    } catch (err) {
      show({
        variant: "error",
        title: "Error adding stock",
        description: getErrorMessage(err, "The stock could not be added"),
      });
    } finally {
      setLoading(false);
    }
  };

  return (
    <form
      onSubmit={form.handleSubmit(onSubmit)}
      className="min-w-0 space-y-4 mt-2"
    >
      <div className="grid gap-3 sm:grid-cols-2">
        <div className="flex gap-1 flex-col">
          <Label htmlFor="stock-quantity">Quantity</Label>
          <Input
            id="stock-quantity"
            type="number"
            min={0}
            step="any"
            {...form.register("quantity")}
          />
          {form.formState.errors.quantity && (
            <p className="text-destructive text-sm">
              {form.formState.errors.quantity.message}
            </p>
          )}
        </div>

        <div className="flex gap-1 flex-col">
          <Label htmlFor="stock-unit">Unit</Label>
          <Controller
            control={form.control}
            name="unitId"
            render={({ field }) => (
              <Select<number>
                items={unitOptions}
                value={
                  typeof field.value === "number" && field.value > 0
                    ? field.value
                    : null
                }
                onValueChange={(value) => field.onChange(value ?? 0)}
              >
                <SelectTrigger id="stock-unit" type="button" className="w-full">
                  <SelectValue placeholder="Select a unit" />
                </SelectTrigger>
                <SelectContent>
                  {unitOptions.length === 0 ? (
                    <SelectItem value={-1} disabled>
                      No compatible unit
                    </SelectItem>
                  ) : (
                    unitOptions.map((option) => (
                      <SelectItem key={option.value} value={option.value}>
                        {option.label}
                      </SelectItem>
                    ))
                  )}
                </SelectContent>
              </Select>
            )}
          />
          {form.formState.errors.unitId && (
            <p className="text-destructive text-sm">
              {form.formState.errors.unitId.message}
            </p>
          )}
        </div>
      </div>

      <StockQuoteSection
        ingredientId={inventory.ingredientId}
        quantity={Number(quantity) || 0}
        unitId={Number(unitId) || 0}
        onSelectChange={setChoice}
      />

      <Button type="submit" disabled={loading}>
        {loading ? "Adding…" : "Add stock"}
      </Button>
    </form>
  );
};

export default StockDialog;
