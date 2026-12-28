import { useQueryClient } from "@tanstack/react-query";
import { Controller, useFieldArray, useForm } from "react-hook-form";
import { useState } from "react";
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
import { CURRENCY_FORMATTERS } from "@/config";
import { useUnits } from "@/features/units";

import {
  productSchema,
  type PackageOption,
  type Product,
  type ProductFormInput,
  type ProductFormValues,
  type ProductItemInput,
} from "@/features/products/types/products.types";

import {
  getProductByCode,
  getProductByName,
  createProduct,
  updateProduct,
} from "@/features/products/api/products.api";

import PackageCombobox from "./PackageCombobox";

const priceFormatter = CURRENCY_FORMATTERS.USD;

interface ProductFormProps {
  product?: Product;
}

const ProductForm = ({ product }: ProductFormProps) => {
  const { close, show } = useFormDialog();
  const queryClient = useQueryClient();
  const isEdit = !!product;
  const { units, isLoading: unitsLoading, error: unitsError } = useUnits();

  // The primary unit of type UNITS (porciones/cantidad): the fixed unit of
  // every recipe line, since a plate is sold by portion, not by weight.
  const unitsPrimary = units.find(
    (unit) => unit.unitType === "UNITS" && unit.isPrimary,
  );

  const form = useForm<ProductFormInput, unknown, ProductFormValues>({
    resolver: zodResolver(productSchema),
    defaultValues: {
      code: product?.code ?? "",
      name: product?.name ?? "",
      items:
        product?.items.map((item) => ({
          lineType: item.lineType,
          recipeId: item.recipeId,
          ingredientId: item.ingredientId,
          quantity: item.quantity,
          unitId: item.unitId,
        })) ?? [],
    },
  });

  const { fields, append, remove } = useFieldArray<
    ProductFormInput,
    "items",
    "key"
  >({
    control: form.control,
    name: "items",
    keyName: "key",
  });

  // Parallel to the field array: the PackageOption picked for each line, kept
  // only to show the name and unit price. The form itself stores
  // recipeId/ingredientId/quantity; this array is display-only state.
  const [lines, setLines] = useState<PackageOption[]>(
    product?.items.map((item) => ({
      type: item.lineType,
      id: item.lineType === "recipe" ? item.recipeId : item.ingredientId,
      name: item.recipeName ?? item.ingredientName ?? "—",
      price: item.unitPrice,
    })) ?? [],
  );

  const items = form.watch("items");
  const total = (items ?? []).reduce((sum, item, index) => {
    const unitPrice = lines[index]?.price ?? 0;
    return sum + (Number(item.quantity) || 0) * unitPrice;
  }, 0);

  const isDisabled =
    isEdit && Object.keys(form.formState.dirtyFields).length === 0;

  const addLine = (option: PackageOption) => {
    const input: ProductItemInput = {
      lineType: option.type,
      recipeId: option.type === "recipe" ? option.id : 0,
      ingredientId: option.type === "ingredient" ? option.id : 0,
      quantity: 1,
      // An ingredient line defaults to the ingredient's own unit; a recipe
      // line is bound to the primary unit of type UNITS (porciones).
      unitId:
        option.type === "ingredient"
          ? (option.unitId ?? 0)
          : (unitsPrimary?.id ?? 0),
    };
    append(input);
    setLines((prev) => [...prev, option]);
  };

  const removeLine = (index: number) => {
    remove(index);
    setLines((prev) => prev.filter((_, i) => i !== index));
  };

  const onSubmit = async (data: ProductFormValues) => {
    try {
      const parsed = productSchema.parse(data);

      if (parsed.code !== undefined) {
        const existingByCode = await getProductByCode(parsed.code);
        if (existingByCode && (!isEdit || existingByCode.id !== product?.id)) {
          form.setError("code", { type: "manual", message: "Existing code" });
          return;
        }
      }

      const existingByName = await getProductByName(parsed.name);
      if (existingByName && (!isEdit || existingByName.id !== product?.id)) {
        form.setError("name", { type: "manual", message: "Existing name" });
        return;
      }

      if (isEdit && product) {
        await updateProduct(product.id, {
          name: parsed.name,
          items: parsed.items,
        });
        show({
          variant: "success",
          title: "Product updated",
          description: "The changes were saved successfully.",
        });
      } else {
        await createProduct(parsed);
        show({
          variant: "success",
          title: "Product created",
          description: "The product was added successfully.",
        });
      }

      close();
      queryClient.invalidateQueries({ queryKey: ["products"] });
    } catch (err) {
      show({
        variant: "error",
        title: isEdit ? "Error updating" : "Error during creation",
        description: getErrorMessage(err, "The product could not be saved"),
      });
    }
  };

  return (
    <form onSubmit={form.handleSubmit(onSubmit)} className="space-y-4 mt-2">
      <div className="flex gap-1 flex-col">
        <Label htmlFor="code">Code</Label>
        <Input
          id="code"
          type="text"
          inputMode="numeric"
          placeholder={isEdit ? "Immutable" : "Automatic"}
          disabled={isEdit}
          {...form.register("code")}
        />
        {form.formState.errors.code && (
          <p className="text-destructive text-sm">
            {form.formState.errors.code.message}
          </p>
        )}
      </div>

      <div className="flex gap-1 flex-col">
        <Label htmlFor="name">Name</Label>
        <Input id="name" {...form.register("name")} />
        {form.formState.errors.name && (
          <p className="text-destructive text-sm">
            {form.formState.errors.name.message}
          </p>
        )}
      </div>

      <div className="flex gap-1 flex-col">
        <Label>Items</Label>
        <PackageCombobox
          ariaLabel="Add package item"
          ariaInvalid={!!form.formState.errors.items}
          // Every line needs its unitId, so no line can be added before the
          // units catalog is available.
          disabled={unitsLoading || !!unitsError}
          onSelect={addLine}
          onError={(err) =>
            show({
              variant: "error",
              title: "Search failed",
              description: getErrorMessage(
                err,
                "The search could not be performed",
              ),
            })
          }
        />
        {unitsError && (
          <p className="text-destructive text-sm">
            The units catalog could not be loaded.
          </p>
        )}
        {form.formState.errors.items && (
          <p className="text-destructive text-sm">
            {form.formState.errors.items.message ?? "Check the item lines"}
          </p>
        )}

        <div className="space-y-2">
          {fields.length === 0 ? (
            <p className="text-sm text-muted-foreground">
              No items yet. Search a plate or an ingredient to add one.
            </p>
          ) : (
            fields.map((field, index) => {
              const unitPrice = lines[index]?.price ?? 0;
              const quantity = Number(items?.[index]?.quantity) || 0;
              const lineTotal = unitPrice * quantity;

              const item = items?.[index];
              const lineType = item?.lineType ?? lines[index]?.type;
              // The unit the line is currently bound to: the one stored on
              // the item (edit) or the default assigned when it was added.
              const currentUnit = units.find(
                (unit) => unit.id === Number(item?.unitId ?? 0),
              );
              // Ingredient lines only list units of the ingredient's own
              // unit type (the type of the bound unit).
              const lineUnitType =
                lines[index]?.unitType ?? currentUnit?.unitType;
              const unitOptions = units
                .filter((unit) => unit.unitType === lineUnitType)
                .map((unit) => ({
                  value: unit.id,
                  label: `${unit.name} (${unit.abbreviation})`,
                }));
              // A recipe line never shows a picker: it is fixed to a unit of
              // type UNITS (the stored one, else the primary).
              const recipeUnit =
                currentUnit?.unitType === "UNITS" ? currentUnit : unitsPrimary;
              const unitError = (
                form.formState.errors.items as unknown as
                  Record<number, { unitId?: { message?: string } }> | undefined
              )?.[index]?.unitId?.message;

              return (
                <div
                  key={field.key}
                  className="grid gap-2 sm:grid-cols-[minmax(0,3fr)_minmax(0,1fr)_minmax(0,1fr)_minmax(0,1fr)_auto] sm:items-center rounded-lg border border-border p-2"
                >
                  <span className="min-w-min truncate">
                    {lines[index]?.name ?? "—"}
                  </span>

                  <Input
                    type="number"
                    min={0}
                    step="any"
                    placeholder="Qty"
                    aria-label={`Item ${index + 1} quantity`}
                    {...form.register(`items.${index}.quantity`, {
                      valueAsNumber: true,
                    })}
                  />

                  {lineType === "recipe" ? (
                    <Input
                      readOnly
                      disabled
                      aria-label={`Item ${index + 1} unit`}
                      value={
                        recipeUnit
                          ? `${recipeUnit.name} (${recipeUnit.abbreviation})`
                          : "quantity/porciones"
                      }
                      className="bg-muted/40"
                    />
                  ) : (
                    <Controller
                      control={form.control}
                      name={`items.${index}.unitId`}
                      render={({ field: unitField }) => {
                        const selected = Number(unitField.value ?? 0);
                        return (
                          <Select<number>
                            items={unitOptions}
                            value={selected > 0 ? selected : null}
                            onValueChange={(value) =>
                              unitField.onChange(value ?? 0)
                            }
                          >
                            <SelectTrigger
                              type="button"
                              className="w-full"
                              aria-label={`Item ${index + 1} unit`}
                              aria-invalid={!!unitError || undefined}
                            >
                              <SelectValue
                                placeholder={
                                  unitsLoading
                                    ? "Loading units…"
                                    : "Select a unit"
                                }
                              />
                            </SelectTrigger>
                            <SelectContent>
                              {unitOptions.length === 0 ? (
                                <SelectItem value={-1} disabled>
                                  {unitsLoading
                                    ? "Loading units…"
                                    : "No units available"}
                                </SelectItem>
                              ) : (
                                unitOptions.map((option) => (
                                  <SelectItem
                                    key={option.value}
                                    value={option.value}
                                  >
                                    {option.label}
                                  </SelectItem>
                                ))
                              )}
                            </SelectContent>
                          </Select>
                        );
                      }}
                    />
                  )}
                  {unitError && (
                    <p className="text-destructive text-xs col-span-full">
                      {unitError}
                    </p>
                  )}

                  <span className="text-sm text-muted-foreground text-right">
                    {priceFormatter.format(lineTotal)}
                  </span>

                  <Button
                    type="button"
                    variant="ghost"
                    size="sm"
                    className="text-destructive hover:text-destructive/80"
                    onClick={() => removeLine(index)}
                  >
                    Remove
                  </Button>
                </div>
              );
            })
          )}
        </div>
      </div>

      <div className="flex gap-1 flex-col">
        <Label>Stock</Label>
        <span className="text-sm font-medium">
          {product ? String(product.stock) : "0"}
        </span>
      </div>

      <div className="flex gap-1 flex-col">
        <Label htmlFor="total">Total price</Label>
        <Input
          id="total"
          readOnly
          value={priceFormatter.format(total)}
          className="bg-muted/40"
        />
        <p className="text-xs text-muted-foreground">
          Calculated automatically from the items.
        </p>
      </div>

      <Button type="submit" disabled={isDisabled}>
        {isEdit ? "Save changes" : "Create"}
      </Button>
    </form>
  );
};

export default ProductForm;
