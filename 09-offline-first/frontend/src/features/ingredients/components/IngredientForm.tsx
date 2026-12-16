import { useQueryClient } from "@tanstack/react-query";
import { Controller, useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";

import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { useFormDialog } from "@/components/FormDialog";
import { getErrorMessage } from "@/lib/errors";
import { useUnits } from "@/features/units";

import {
  ingredientSchema,
  type Ingredient,
  type IngredientFormInput,
  type IngredientFormValues,
} from "../types/ingredients.types";
import { createIngredient, updateIngredient } from "../api/ingredients.api";

interface IngredientFormProps {
  ingredient?: Ingredient;
}

const IngredientForm = ({ ingredient }: IngredientFormProps) => {
  const { close, show } = useFormDialog();
  const queryClient = useQueryClient();
  const { units, isLoading: unitsLoading } = useUnits();
  const isEdit = !!ingredient;

  const form = useForm<IngredientFormInput, unknown, IngredientFormValues>({
    resolver: zodResolver(ingredientSchema),
    defaultValues: {
      name: ingredient?.name ?? "",
      stock: ingredient?.stock ?? 0,
      unitId: ingredient?.unitId ?? 0,
    },
  });

  // Ingredients are the canonical items: they are always measured in the
  // primary unit of their type (g, ml, unit...). Purchase offers and recipe
  // lines can use any other unit of the same type.
  const unitOptions = units
    .filter((unit) => unit.isPrimary)
    .map((unit) => ({
      value: unit.id,
      label: `${unit.name} (${unit.abbreviation})`,
    }));

  const isDisabled =
    isEdit && Object.keys(form.formState.dirtyFields).length === 0;

  const onSubmit = async (data: IngredientFormValues) => {
    try {
      const parsed = ingredientSchema.parse(data);

      if (isEdit && ingredient) {
        const { dirtyFields } = form.formState;
        const changes: Partial<IngredientFormValues> = {};

        if (dirtyFields.name) changes.name = parsed.name;
        if (dirtyFields.stock) changes.stock = parsed.stock;
        if (dirtyFields.unitId) changes.unitId = parsed.unitId;

        if (Object.keys(changes).length === 0) {
          close();
          return;
        }

        await updateIngredient(ingredient.id, changes);
        show({
          variant: "success",
          title: "Ingredient updated",
          description: "The changes were saved successfully.",
        });
      } else {
        await createIngredient(parsed);
        show({
          variant: "success",
          title: "Ingredient created",
          description: "The ingredient was added successfully.",
        });
      }

      close();
      void queryClient.invalidateQueries({ queryKey: ["ingredients"] });
      void queryClient.invalidateQueries({ queryKey: ["inventory"] });
      void queryClient.invalidateQueries({ queryKey: ["recipes"] });
      // The base unit of an ingredient feeds both caches: recipe totals and
      // the cached product price.
      void queryClient.invalidateQueries({ queryKey: ["products"] });
    } catch (err) {
      show({
        variant: "error",
        title: isEdit ? "Error updating" : "Error during creation",
        description: getErrorMessage(err, "The ingredient could not be saved"),
      });
    }
  };

  return (
    <form onSubmit={form.handleSubmit(onSubmit)} className="space-y-4 mt-2">
      <div className="flex gap-1 flex-col">
        <Label htmlFor="ingredient-name">Name</Label>
        <Input
          id="ingredient-name"
          placeholder="e.g. Flour"
          {...form.register("name")}
        />
        {form.formState.errors.name && (
          <p className="text-destructive text-sm">
            {form.formState.errors.name.message}
          </p>
        )}
      </div>

      <div className="flex gap-1 flex-col">
        <Label htmlFor="ingredient-stock">Stock</Label>
        <Input
          id="ingredient-stock"
          type="text"
          inputMode="decimal"
          placeholder="e.g. 5000"
          {...form.register("stock")}
        />
        {form.formState.errors.stock && (
          <p className="text-destructive text-sm">
            {form.formState.errors.stock.message}
          </p>
        )}
        <p className="text-xs text-muted-foreground">
          How much is on hand, measured in the base unit. A sale spends it.
        </p>
      </div>

      <div className="flex gap-1 flex-col">
        <Label htmlFor="ingredient-unit">Unit</Label>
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
              disabled={unitsLoading}
            >
              <SelectTrigger
                id="ingredient-unit"
                type="button"
                className="w-full"
                aria-invalid={!!form.formState.errors.unitId}
              >
                <SelectValue placeholder="Select a base unit" />
              </SelectTrigger>
              <SelectContent>
                {unitOptions.length === 0 ? (
                  <SelectItem value={-1} disabled>
                    No units available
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
        <p className="text-xs text-muted-foreground">
          Purchase offers and recipe lines can use other units of the same
          type.
        </p>
      </div>

      <Button type="submit" disabled={isDisabled}>
        {isEdit ? "Save changes" : "Create"}
      </Button>
    </form>
  );
};

export default IngredientForm;
