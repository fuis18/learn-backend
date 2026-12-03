import {
  Controller,
  useFieldArray,
  useFormContext,
  useWatch,
} from "react-hook-form";
import type { FieldPath } from "react-hook-form";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { useIngredients } from "@/features/ingredients";
import { useUnits } from "@/features/units";
import type {
  IngredientFormValue,
  RecipeFormValues,
} from "../../types/recipes.types";
import { emptyIngredient } from "../../utils/recipeForm";
import { getNestedError } from "./formErrors";

const IngredientsEditor = () => {
  const {
    control,
    register,
    setValue,
    formState: { errors },
  } = useFormContext<RecipeFormValues>();
  const { ingredients, isLoading: ingredientsLoading } = useIngredients();
  const { units } = useUnits();

  const { fields, append, remove } = useFieldArray<
    RecipeFormValues,
    "ingredients",
    "key"
  >({
    control,
    name: "ingredients",
    keyName: "key",
  });

  const values = useWatch({
    control,
    name: "ingredients",
  }) as IngredientFormValue[] | undefined;

  const fieldPath = (index: number, field: keyof IngredientFormValue) =>
    `ingredients.${index}.${field}` as FieldPath<RecipeFormValues>;

  const ingredientOptions = ingredients.map((ingredient) => ({
    value: ingredient.id,
    label: `${ingredient.name} (${ingredient.unit.abbreviation})`,
  }));

  return (
    <section className="space-y-2 border-t pt-4">
      <div className="flex items-center justify-between gap-2">
        <h3 className="text-sm font-semibold">Ingredients</h3>
        <Button
          type="button"
          variant="outline"
          size="sm"
          onClick={() => append(emptyIngredient())}
        >
          Add ingredient
        </Button>
      </div>

      {fields.length === 0 ? (
        <p className="text-sm text-muted-foreground">No ingredients yet.</p>
      ) : (
        <div className="space-y-3">
          {fields.map((field, index) => {
            const ingredientValue = values?.[index];
            if (!ingredientValue) return null;

            const selected = ingredients.find(
              (ingredient) => ingredient.id === ingredientValue.ingredientId,
            );
            const unitOptions = units
              .filter(
                (unit) => !selected || unit.unitType === selected.unit.unitType,
              )
              .map((unit) => ({
                value: unit.id,
                label: `${unit.name} (${unit.abbreviation})`,
              }));

            const ingredientError = getNestedError(
              errors,
              fieldPath(index, "ingredientId"),
            );
            const quantityError = getNestedError(
              errors,
              fieldPath(index, "quantity"),
            );
            const unitError = getNestedError(
              errors,
              fieldPath(index, "unitId"),
            );

            return (
              <div
                key={field.key}
                className="space-y-2 rounded-lg border border-border p-3"
              >
                <div className="grid gap-2 sm:grid-cols-[minmax(0,2fr)_minmax(0,1fr)_minmax(0,1fr)_auto] sm:items-start">
                  <div className="flex flex-col gap-1">
                    <Controller
                      control={control}
                      name={fieldPath(index, "ingredientId")}
                      render={({ field: ingredientField }) => (
                        <Select<number>
                          items={ingredientOptions}
                          value={
                            typeof ingredientField.value === "number" &&
                            ingredientField.value > 0
                              ? ingredientField.value
                              : null
                          }
                          onValueChange={(value) => {
                            const nextId = value ?? 0;
                            ingredientField.onChange(nextId);
                            const next = ingredients.find(
                              (item) => item.id === nextId,
                            );
                            if (next) {
                              setValue(fieldPath(index, "unitId"), next.unitId, {
                                shouldDirty: true,
                                shouldValidate: true,
                              });
                            }
                          }}
                          disabled={ingredientsLoading}
                        >
                          <SelectTrigger
                            type="button"
                            className="w-full"
                            aria-label={`Ingredient ${index + 1} ingredient`}
                            aria-invalid={!!ingredientError}
                          >
                            <SelectValue placeholder="Select an ingredient" />
                          </SelectTrigger>
                          <SelectContent>
                            {ingredientOptions.length === 0 ? (
                              <SelectItem value={-1} disabled>
                                No ingredients available
                              </SelectItem>
                            ) : (
                              ingredientOptions.map((option) => (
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
                      )}
                    />
                    <p className="text-xs text-muted-foreground">
                      {selected
                        ? `${selected.pricePerUnit.toFixed(4)} / ${selected.unit.abbreviation}`
                        : "Create ingredients first"}
                    </p>
                  </div>

                  <Input
                    type="number"
                    min={0}
                    step="any"
                    placeholder="Qty"
                    aria-label={`Ingredient ${index + 1} quantity`}
                    aria-invalid={!!quantityError}
                    {...register(fieldPath(index, "quantity"), {
                      valueAsNumber: true,
                    })}
                  />

                  <Controller
                    control={control}
                    name={fieldPath(index, "unitId")}
                    render={({ field: unitField }) => (
                      <Select<number>
                        items={unitOptions}
                        value={
                          typeof unitField.value === "number" &&
                          unitField.value > 0
                            ? unitField.value
                            : null
                        }
                        onValueChange={(value) =>
                          unitField.onChange(value ?? 0)
                        }
                      >
                        <SelectTrigger
                          type="button"
                          className="w-full"
                          aria-label={`Ingredient ${index + 1} unit`}
                          aria-invalid={!!unitError}
                        >
                          <SelectValue placeholder="Unit" />
                        </SelectTrigger>
                        <SelectContent>
                          {unitOptions.length === 0 ? (
                            <SelectItem value={-1} disabled>
                              Select an ingredient first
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
                    )}
                  />

                  <Button
                    type="button"
                    variant="ghost"
                    size="sm"
                    className="text-destructive hover:text-destructive/80"
                    onClick={() => remove(index)}
                  >
                    Remove
                  </Button>
                </div>

                <div className="grid gap-2 sm:grid-cols-[auto_minmax(0,1fr)] sm:items-center">
                  <Controller
                    control={control}
                    name={
                      fieldPath(index, "optional") as FieldPath<RecipeFormValues>
                    }
                    render={({ field: optionalField }) => (
                      <label className="flex items-center gap-2 text-sm">
                        <Checkbox
                          checked={Boolean(optionalField.value)}
                          onCheckedChange={(checked) =>
                            optionalField.onChange(Boolean(checked))
                          }
                        />
                        Optional
                      </label>
                    )}
                  />
                  <Input
                    placeholder="Notes (optional)"
                    aria-label={`Ingredient ${index + 1} notes`}
                    {...register(fieldPath(index, "notes"))}
                  />
                </div>

                {(ingredientError || quantityError || unitError) && (
                  <div className="space-y-0.5">
                    {ingredientError && (
                      <p className="text-destructive text-sm">
                        {ingredientError.message}
                      </p>
                    )}
                    {quantityError && (
                      <p className="text-destructive text-sm">
                        {quantityError.message}
                      </p>
                    )}
                    {unitError && (
                      <p className="text-destructive text-sm">
                        {unitError.message}
                      </p>
                    )}
                  </div>
                )}
              </div>
            );
          })}
        </div>
      )}
    </section>
  );
};

export default IngredientsEditor;
