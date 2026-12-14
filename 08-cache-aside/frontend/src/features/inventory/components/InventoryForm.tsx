import { useEffect } from "react";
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

import {
  createInventory,
  updateInventory,
} from "../api/inventory.api";

interface InventoryFormProps {
  inventory?: Inventory;
  /** Pre-selects the ingredient on create (ignored when editing): the
   *  accordion panel of an ingredient adds presentations for it. */
  defaultIngredientId?: number;
}

const InventoryForm = ({ inventory, defaultIngredientId }: InventoryFormProps) => {
  const { close, show } = useFormDialog();
  const queryClient = useQueryClient();
  const { ingredients } = useIngredients();
  const { units } = useUnits();
  const isEdit = !!inventory;

  const form = useForm<InventoryFormInput, unknown, InventoryFormValues>({
    resolver: zodResolver(inventorySchema),
    defaultValues: {
      price: inventory?.price ?? 0,
      ingredientId: inventory?.ingredientId ?? defaultIngredientId ?? 0,
      packageQuantity: inventory?.packageQuantity ?? 1,
      unitId: inventory?.unitId ?? 0,
    },
  });

  const ingredientId = useWatch({
    control: form.control,
    name: "ingredientId",
  });

  const unitId = useWatch({
    control: form.control,
    name: "unitId",
  });

  const selectedIngredient = ingredients.find(
    (ingredient) => ingredient.id === Number(ingredientId),
  );

  // A pre-selected ingredient also picks its base unit, the same way the
  // combobox does when the user chooses one. It only fills an empty unit:
  // a unit the user picked is never overwritten. (The watched value is
  // unknown because the schema coerces the input.)
  useEffect(() => {
    if (isEdit || !selectedIngredient) return;
    if (Number(unitId ?? 0) > 0) return;
    form.setValue("unitId", selectedIngredient.unitId, {
      shouldValidate: true,
    });
  }, [isEdit, selectedIngredient, unitId, form]);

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
    void queryClient.invalidateQueries({ queryKey: ["ingredients"] });
    void queryClient.invalidateQueries({ queryKey: ["recipes"] });
    // A presentation write can change the cheapest price per base unit, which
    // both caches (recipe totals and product prices) summarize.
    void queryClient.invalidateQueries({ queryKey: ["products"] });
  };

  const isDisabled =
    isEdit && Object.keys(form.formState.dirtyFields).length === 0;

  const onSubmit = async (data: InventoryFormValues) => {
    try {
      const parsed = inventorySchema.parse(data);

      if (isEdit && inventory) {
        const { dirtyFields } = form.formState;

        const changes: Partial<CreateInventory> = {};

        if (dirtyFields.price) changes.price = parsed.price;
        if (dirtyFields.ingredientId) changes.ingredientId = parsed.ingredientId;
        if (dirtyFields.packageQuantity)
          changes.packageQuantity = parsed.packageQuantity;
        if (dirtyFields.unitId) changes.unitId = parsed.unitId;

        if (Object.keys(changes).length === 0) {
          close();
          return;
        }

        await updateInventory(inventory.id, changes);

        show({
          variant: "success",
          title: "Inventory updated",
          description: "The changes were saved successfully.",
        });
      } else {
        await createInventory(parsed);

        show({
          variant: "success",
          title: "Inventory created",
          description: "The presentation was added successfully.",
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
    <form onSubmit={form.handleSubmit(onSubmit)} className="space-y-4 mt-2">
      {isEdit && inventory && (
        <p className="text-sm text-muted-foreground">
          {inventory.name}
          <span className="text-xs"> (derived from the ingredient)</span>
        </p>
      )}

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
          <Label htmlFor="inventory-package-quantity">Package quantity</Label>
          <Input
            id="inventory-package-quantity"
            type="text"
            {...form.register("packageQuantity")}
          />
          {form.formState.errors.packageQuantity && (
            <p className="text-destructive text-sm">
              {form.formState.errors.packageQuantity.message}
            </p>
          )}
        </div>

        <div className="flex gap-1 flex-col">
          <Label htmlFor="inventory-unit">Package unit</Label>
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

      <div className="flex gap-1 flex-col">
        <Label htmlFor="inventory-price">Package price</Label>
        <Input id="inventory-price" type="text" {...form.register("price")} />
        {form.formState.errors.price && (
          <p className="text-destructive text-sm">
            {form.formState.errors.price.message}
          </p>
        )}
      </div>

      <Button type="submit" disabled={isDisabled}>
        {isEdit ? "Save changes" : "Create"}
      </Button>
    </form>
  );
};

export default InventoryForm;
