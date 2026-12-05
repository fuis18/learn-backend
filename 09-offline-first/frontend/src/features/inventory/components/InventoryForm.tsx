import { useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { Controller, useForm, useWatch } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";

import { Label } from "@/components/ui/label";
import { Input } from "@/components/ui/input";
import { Button } from "@/components/ui/button";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { useFormDialog } from "@/components/FormDialog";
import { getErrorMessage } from "@/lib/errors";
import { IngredientCombobox, useIngredients } from "@/features/ingredients";
import { useUnits } from "@/features/units";

import {
  inventorySchema,
  type CreateInventory,
  type Inventory,
  type InventoryFormInput,
  type InventoryFormValues,
} from "../types/inventory.types";

import { createInventory, updateInventory } from "../api/inventory.api";
import StockQuoteSection, {
  CUSTOM_SUPPLIER,
  type SupplierChoice,
} from "./StockQuoteSection";

interface InventoryFormProps {
  inventory?: Inventory;
}

const InventoryForm = ({ inventory }: InventoryFormProps) => {
  const { close, show } = useFormDialog();
  const queryClient = useQueryClient();
  const { ingredients } = useIngredients();
  const { units } = useUnits();
  const isEdit = !!inventory;

  // The supplier row picked in the quote table: "custom" (the preselected
  // one, total 0) keeps the typed quantity; a supplier stores what arrives.
  const [choice, setChoice] = useState<SupplierChoice>(CUSTOM_SUPPLIER);

  const form = useForm<InventoryFormInput, unknown, InventoryFormValues>({
    resolver: zodResolver(inventorySchema),
    defaultValues: {
      name: inventory?.name ?? "",
      ingredientId: inventory?.ingredientId ?? 0,
      quantity: inventory?.quantity ?? 0,
      unitId: inventory?.unitId ?? 0,
    },
  });

  const ingredientId = useWatch({
    control: form.control,
    name: "ingredientId",
  });
  const quantity = useWatch({ control: form.control, name: "quantity" });
  const unitId = useWatch({ control: form.control, name: "unitId" });

  const selectedIngredient = ingredients.find(
    (ingredient) => ingredient.id === Number(ingredientId),
  );

  // The quantity accepts any unit compatible with the ingredient's
  // (the edit dialog fixes it to the ingredient's own unit, because that
  // is what the accumulated stock is stored in).
  const unitOptions = units
    .filter(
      (unit) =>
        !selectedIngredient ||
        unit.unitType === selectedIngredient.unit.unitType,
    )
    .map((unit) => ({
      value: unit.id,
      label: `${unit.name} (${unit.abbreviation})`,
    }));

  const invalidateRelated = () => {
    void queryClient.invalidateQueries({ queryKey: ["inventory"] });
  };

  const isDisabled =
    isEdit && Object.keys(form.formState.dirtyFields).length === 0;

  const onSubmit = async (data: InventoryFormValues) => {
    try {
      const parsed = inventorySchema.parse(data);

      if (isEdit && inventory) {
        const { dirtyFields } = form.formState;

        const changes: Partial<CreateInventory> = {};

        if (dirtyFields.name) changes.name = parsed.name;
        if (dirtyFields.ingredientId) changes.ingredientId = parsed.ingredientId;
        if (dirtyFields.quantity) changes.quantity = parsed.quantity;

        if (Object.keys(changes).length === 0) {
          close();
          return;
        }

        // A manual correction of the accumulated stock: the backend stores
        // it in the ingredient's own unit.
        await updateInventory(inventory.id, changes);

        show({
          variant: "success",
          title: "Inventory updated",
          description: "The changes were saved successfully.",
        });
      } else if (choice.type === "supplier") {
        const { candidate } = choice;
        // The chosen presentation stores what physically arrives (packages ×
        // package size), already in the ingredient's own unit — sending no
        // unitId makes the backend read it in the ingredient's unit.
        const created = await createInventory({
          name: parsed.name,
          ingredientId: parsed.ingredientId,
          quantity: candidate.amount,
        });

        show({
          variant: "success",
          title: "Inventory created",
          description: `+${candidate.amount} ${created.unit.abbreviation} of ${created.ingredient.name} from ${candidate.supplier.name}.`,
        });
      } else {
        await createInventory({
          name: parsed.name,
          ingredientId: parsed.ingredientId,
          quantity: parsed.quantity,
          unitId: parsed.unitId || undefined,
        });

        show({
          variant: "success",
          title: "Inventory created",
          description: "The stock was added successfully.",
        });
      }

      close();
      invalidateRelated();
    } catch (err) {
      show({
        variant: "error",
        title: isEdit ? "Error updating" : "Error during creation",
        description: getErrorMessage(err, "The item could not be saved"),
      });
    }
  };

  return (
    <form
      onSubmit={form.handleSubmit(onSubmit)}
      className="min-w-0 space-y-4 mt-2"
    >
      <div className="flex gap-1 flex-col">
        <Label htmlFor="inventory-name">Stock name</Label>
        <Input
          id="inventory-name"
          placeholder="e.g. Flour bin"
          {...form.register("name")}
        />
        {form.formState.errors.name && (
          <p className="text-destructive text-sm">
            {form.formState.errors.name.message}
          </p>
        )}
      </div>

      <div className="flex gap-1 flex-col">
        <Label htmlFor="inventory-ingredient">Ingredient</Label>
        <Controller
          control={form.control}
          name="ingredientId"
          render={({ field }) => (
            <IngredientCombobox
              value={
                typeof field.value === "number" && field.value > 0
                  ? field.value
                  : 0
              }
              selectedName={selectedIngredient?.name}
              ariaLabel="Inventory ingredient"
              ariaInvalid={!!form.formState.errors.ingredientId}
              onChange={(ingredient) => {
                field.onChange(ingredient.id);
                form.setValue("unitId", ingredient.unitId, {
                  shouldDirty: true,
                  shouldValidate: true,
                });
              }}
              onError={(err) =>
                show({
                  variant: "error",
                  title: "Search failed",
                  description: getErrorMessage(
                    err,
                    "The ingredient search could not be performed",
                  ),
                })
              }
            />
          )}
        />
        {form.formState.errors.ingredientId && (
          <p className="text-destructive text-sm">
            {form.formState.errors.ingredientId.message}
          </p>
        )}
      </div>

      <div className="grid gap-3 sm:grid-cols-2">
        <div className="flex gap-1 flex-col">
          <Label htmlFor="inventory-quantity">
            {isEdit ? "Quantity (corrected by hand)" : "Quantity"}
          </Label>
          <Input
            id="inventory-quantity"
            type="text"
            {...form.register("quantity")}
          />
          {form.formState.errors.quantity && (
            <p className="text-destructive text-sm">
              {form.formState.errors.quantity.message}
            </p>
          )}
        </div>

        <div className="flex gap-1 flex-col">
          <Label htmlFor="inventory-unit">
            {isEdit ? "Stored unit (fixed)" : "Quantity unit"}
          </Label>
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
                disabled={isEdit}
                onValueChange={(value) => field.onChange(value ?? 0)}
              >
                <SelectTrigger
                  id="inventory-unit"
                  type="button"
                  className="w-full"
                  aria-invalid={!!form.formState.errors.unitId}
                >
                  <SelectValue placeholder="Select a unit" />
                </SelectTrigger>
                <SelectContent>
                  {unitOptions.length === 0 ? (
                    <SelectItem value={-1} disabled>
                      Select an ingredient first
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

      {!isEdit && (
        <StockQuoteSection
          ingredientId={Number(ingredientId) || 0}
          quantity={Number(quantity) || 0}
          unitId={Number(unitId) || 0}
          onSelectChange={setChoice}
        />
      )}

      <Button type="submit" disabled={isDisabled}>
        {isEdit ? "Save changes" : "Create"}
      </Button>
    </form>
  );
};

export default InventoryForm;
