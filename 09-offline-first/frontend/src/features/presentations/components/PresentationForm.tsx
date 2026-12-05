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
import { useSuppliers } from "@/features/suppliers";

import {
  presentationSchema,
  type CreatePresentation,
  type Presentation,
  type PresentationFormInput,
  type PresentationFormValues,
} from "../types/presentations.types";

import {
  useCreatePresentation,
  useUpdatePresentation,
} from "../hooks/usePresentations";

interface PresentationFormProps {
  presentation?: Presentation;
  /** Pre-selected supplier for create (ignored when editing). */
  defaultSupplierId?: number;
}

/** Create/edit form for a supplier presentation (react-hook-form + zod,
 * like the supplier/inventory forms). */
const PresentationForm = ({
  presentation,
  defaultSupplierId,
}: PresentationFormProps) => {
  const { close, show } = useFormDialog();
  const { ingredients } = useIngredients();
  const { units } = useUnits();
  const { data: suppliers } = useSuppliers();
  const createMutation = useCreatePresentation();
  const updateMutation = useUpdatePresentation();
  const isEdit = !!presentation;

  const form = useForm<PresentationFormInput, unknown, PresentationFormValues>(
    {
      resolver: zodResolver(presentationSchema),
      defaultValues: {
        supplierId: presentation?.supplierId ?? defaultSupplierId ?? 0,
        ingredientId: presentation?.ingredientId ?? 0,
        packageQuantity: presentation?.packageQuantity ?? 1,
        unitId: presentation?.unitId ?? 0,
        price: presentation?.price ?? 0,
      },
    },
  );

  const ingredientId = useWatch({
    control: form.control,
    name: "ingredientId",
  });

  const selectedIngredient = ingredients.find(
    (ingredient) => ingredient.id === Number(ingredientId),
  );

  // A package can only be measured in a unit compatible with the
  // ingredient's.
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

  const supplierOptions = (suppliers ?? []).map((supplier) => ({
    value: supplier.id,
    label: supplier.name,
  }));

  const isDisabled =
    isEdit && Object.keys(form.formState.dirtyFields).length === 0;

  const onSubmit = async (data: PresentationFormValues) => {
    try {
      const parsed = presentationSchema.parse(data);

      if (isEdit && presentation) {
        const { dirtyFields } = form.formState;

        const changes: Partial<CreatePresentation> = {};

        if (dirtyFields.supplierId) changes.supplierId = parsed.supplierId;
        if (dirtyFields.ingredientId) changes.ingredientId = parsed.ingredientId;
        if (dirtyFields.packageQuantity)
          changes.packageQuantity = parsed.packageQuantity;
        if (dirtyFields.unitId) changes.unitId = parsed.unitId;
        if (dirtyFields.price) changes.price = parsed.price;

        if (Object.keys(changes).length === 0) {
          close();
          return;
        }

        await updateMutation.mutateAsync({
          id: presentation.id,
          input: changes,
        });

        show({
          variant: "success",
          title: "Presentation updated",
          description: "The changes were saved successfully.",
        });
      } else {
        await createMutation.mutateAsync({
          supplierId: parsed.supplierId,
          ingredientId: parsed.ingredientId,
          packageQuantity: parsed.packageQuantity,
          unitId: parsed.unitId || undefined,
          price: parsed.price,
        });

        show({
          variant: "success",
          title: "Presentation created",
          description: "The offer was added successfully.",
        });
      }

      close();
    } catch (err) {
      show({
        variant: "error",
        title: isEdit ? "Error updating" : "Error during creation",
        description: getErrorMessage(err, "The offer could not be saved"),
      });
    }
  };

  return (
    <form onSubmit={form.handleSubmit(onSubmit)} className="space-y-4 mt-2">
      <div className="flex gap-1 flex-col">
        <Label htmlFor="presentation-supplier">Supplier</Label>
        <Controller
          control={form.control}
          name="supplierId"
          render={({ field }) => (
            <Select<number>
              items={supplierOptions}
              value={
                typeof field.value === "number" && field.value > 0
                  ? field.value
                  : null
              }
              onValueChange={(value) => field.onChange(value ?? 0)}
            >
              <SelectTrigger
                id="presentation-supplier"
                type="button"
                className="w-full"
                aria-invalid={!!form.formState.errors.supplierId}
              >
                <SelectValue placeholder="Select a supplier" />
              </SelectTrigger>
              <SelectContent>
                {supplierOptions.length === 0 ? (
                  <SelectItem value={-1} disabled>
                    Create a supplier first
                  </SelectItem>
                ) : (
                  supplierOptions.map((option) => (
                    <SelectItem key={option.value} value={option.value}>
                      {option.label}
                    </SelectItem>
                  ))
                )}
              </SelectContent>
            </Select>
          )}
        />
        {form.formState.errors.supplierId && (
          <p className="text-destructive text-sm">
            {form.formState.errors.supplierId.message}
          </p>
        )}
      </div>

      <div className="flex gap-1 flex-col">
        <Label htmlFor="presentation-ingredient">Ingredient</Label>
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
              ariaLabel="Presentation ingredient"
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
          <Label htmlFor="presentation-package-quantity">
            Package quantity
          </Label>
          <Input
            id="presentation-package-quantity"
            type="text"
            placeholder="e.g. 1000"
            {...form.register("packageQuantity")}
          />
          {form.formState.errors.packageQuantity && (
            <p className="text-destructive text-sm">
              {form.formState.errors.packageQuantity.message}
            </p>
          )}
        </div>

        <div className="flex gap-1 flex-col">
          <Label htmlFor="presentation-unit">Package unit</Label>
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
                  id="presentation-unit"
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
        <Label htmlFor="presentation-price">Package price</Label>
        <Input
          id="presentation-price"
          type="text"
          placeholder="e.g. 2.50"
          {...form.register("price")}
        />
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

export default PresentationForm;
