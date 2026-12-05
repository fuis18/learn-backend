import { useEffect } from "react";
import {
  Controller,
  useFieldArray,
  useFormContext,
  useWatch,
} from "react-hook-form";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { Textarea } from "@/components/ui/textarea";
import type {
  Recipe,
  RecipeFormValues,
  StepFormValue,
} from "../../types/recipes.types";
import { emptyStep, stepsTotalDuration } from "../../utils/recipeForm";
import { getNestedError } from "./formErrors";

const stepTypeOptions: ReadonlyArray<{
  value: StepFormValue["type"];
  label: string;
}> = [
  { value: "instruction", label: "Instruction" },
  { value: "subrecipe", label: "Subrecipe" },
];

interface StepsEditorProps {
  recipes: Recipe[];
  currentRecipeId?: number;
}

const StepsEditor = ({ recipes, currentRecipeId }: StepsEditorProps) => {
  const {
    control,
    register,
    setValue,
    formState: { errors },
  } = useFormContext<RecipeFormValues>();

  const { fields, append, remove } = useFieldArray<
    RecipeFormValues,
    "steps",
    "key"
  >({
    control,
    name: "steps",
    keyName: "key",
  });

  const steps = useWatch({
    control,
    name: "steps",
  }) as StepFormValue[] | undefined;

  const availableRecipes = recipes.filter(
    (recipe) => recipe.id !== currentRecipeId,
  );
  const subRecipeOptions = availableRecipes.map((recipe) => ({
    value: recipe.id,
    label: recipe.name,
  }));

  const fieldPath = <Field extends keyof StepFormValue>(
    index: number,
    field: Field,
  ) => `steps.${index}.${field}` as `steps.${number}.${Field}`;

  // Drop references to recipes that were deleted while this form was open.
  useEffect(() => {
    const availableIds = new Set(
      recipes
        .filter((recipe) => recipe.id !== currentRecipeId)
        .map((recipe) => recipe.id),
    );

    steps?.forEach((step, index) => {
      if (
        step.type === "subrecipe" &&
        step.subRecipeId > 0 &&
        !availableIds.has(step.subRecipeId)
      ) {
        setValue(`steps.${index}.subRecipeId` as const, 0, {
          shouldDirty: true,
        });
      }
    });
  }, [recipes, currentRecipeId, steps, setValue]);

  // The total duration is decided by the steps: it is the sum of their
  // durations, shown live so the form replaces the old preparation/cooking
  // inputs.
  const totalDuration = stepsTotalDuration(steps ?? []);

  return (
    <section className="space-y-2 border-t pt-4">
      <div className="flex items-center justify-between gap-2">
        <div className="flex items-baseline gap-2">
          <h3 className="text-sm font-semibold">Steps</h3>
          <span className="text-xs text-muted-foreground">
            Total {totalDuration} min
          </span>
        </div>
        <Button
          type="button"
          variant="outline"
          size="sm"
          onClick={() => append(emptyStep())}
        >
          Add step
        </Button>
      </div>

      {fields.length === 0 ? (
        <p className="text-sm text-muted-foreground">No steps yet.</p>
      ) : (
        <div className="space-y-3">
          {fields.map((field, index) => {
            const step = steps?.[index];
            if (!step) return null;

            const instructionError = getNestedError(
              errors,
              fieldPath(index, "instruction"),
            );
            const subRecipeError = getNestedError(
              errors,
              fieldPath(index, "subRecipeId"),
            );
            const durationError = getNestedError(
              errors,
              fieldPath(index, "durationMin"),
            );

            return (
              <div
                key={field.key}
                className="space-y-2 rounded-lg border border-border p-3"
              >
                <div className="flex items-center justify-between gap-2">
                  <span className="text-sm font-medium">
                    Step {index + 1}
                  </span>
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

                <div className="grid gap-2 sm:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
                  <Controller
                    control={control}
                    name={fieldPath(index, "type")}
                    render={({ field: typeField }) => (
                      <Select<StepFormValue["type"]>
                        items={stepTypeOptions}
                        value={typeField.value}
                        onValueChange={(nextType) => {
                          if (nextType === null) return;

                          typeField.onChange(nextType);

                          if (nextType === "instruction") {
                            setValue(fieldPath(index, "subRecipeId"), 0, {
                              shouldDirty: true,
                            });
                          } else {
                            setValue(fieldPath(index, "instruction"), "", {
                              shouldDirty: true,
                            });
                          }
                        }}
                      >
                        <SelectTrigger
                          type="button"
                          className="w-full"
                          aria-label={`Step ${index + 1} type`}
                        >
                          <SelectValue />
                        </SelectTrigger>
                        <SelectContent>
                          {stepTypeOptions.map((option) => (
                            <SelectItem key={option.value} value={option.value}>
                              {option.label}
                            </SelectItem>
                          ))}
                        </SelectContent>
                      </Select>
                    )}
                  />

                  <Input
                    type="number"
                    min={0}
                    step={1}
                    placeholder="Duration (min)"
                    aria-label={`Step ${index + 1} duration`}
                    aria-invalid={!!durationError}
                    {...register(fieldPath(index, "durationMin"), {
                      valueAsNumber: true,
                    })}
                  />
                </div>

                {step.type === "instruction" ? (
                  <Textarea
                    placeholder="Describe this step"
                    aria-label={`Step ${index + 1} instruction`}
                    aria-invalid={!!instructionError}
                    {...register(fieldPath(index, "instruction"))}
                  />
                ) : (
                  <Controller
                    control={control}
                    name={fieldPath(index, "subRecipeId")}
                    render={({ field: subRecipeField }) => (
                      <Select<number>
                        items={subRecipeOptions}
                        value={
                          subRecipeField.value > 0
                            ? subRecipeField.value
                            : null
                        }
                        onValueChange={(value) =>
                          subRecipeField.onChange(value ?? 0)
                        }
                      >
                        <SelectTrigger
                          type="button"
                          className="w-full"
                          aria-label={`Step ${index + 1} subrecipe`}
                          aria-invalid={!!subRecipeError}
                        >
                          <SelectValue placeholder="Select a subrecipe" />
                        </SelectTrigger>
                        <SelectContent>
                          {subRecipeOptions.length === 0 ? (
                            <SelectItem value={-1} disabled>
                              No recipes available
                            </SelectItem>
                          ) : (
                            subRecipeOptions.map((option) => (
                              <SelectItem key={option.value} value={option.value}>
                                {option.label}
                              </SelectItem>
                            ))
                          )}
                        </SelectContent>
                      </Select>
                    )}
                  />
                )}

                <Input
                  placeholder="Notes (optional)"
                  aria-label={`Step ${index + 1} notes`}
                  {...register(fieldPath(index, "notes"))}
                />

                {(instructionError || subRecipeError || durationError) && (
                  <div className="space-y-0.5">
                    {instructionError && (
                      <p className="text-destructive text-sm">
                        {instructionError.message}
                      </p>
                    )}
                    {subRecipeError && (
                      <p className="text-destructive text-sm">
                        {subRecipeError.message}
                      </p>
                    )}
                    {durationError && (
                      <p className="text-destructive text-sm">
                        {durationError.message}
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

export default StepsEditor;
