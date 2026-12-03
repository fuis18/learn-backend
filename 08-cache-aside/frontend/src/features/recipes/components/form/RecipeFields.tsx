import { Controller, useFormContext } from "react-hook-form";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { Textarea } from "@/components/ui/textarea";
import type {
  DifficultyLevel,
  RecipeFormValues,
} from "../../types/recipes.types";
import TagsInput from "./TagsInput";

const levelOptions: ReadonlyArray<{
  value: DifficultyLevel;
  label: string;
}> = [
  { value: "Easy", label: "Easy" },
  { value: "Medium", label: "Medium" },
  { value: "Hard", label: "Hard" },
];

const RecipeFields = () => {
  const {
    control,
    register,
    formState: { errors },
  } = useFormContext<RecipeFormValues>();

  return (
    <section className="space-y-3">
      <div className="flex flex-col gap-1">
        <Label htmlFor="recipe-name">Name</Label>
        <Input
          id="recipe-name"
          placeholder="e.g. Chicken curry"
          aria-invalid={!!errors.name}
          {...register("name")}
        />
        {errors.name && (
          <p className="text-destructive text-sm">{errors.name.message}</p>
        )}
      </div>

      <div className="flex flex-col gap-1">
        <Label htmlFor="recipe-description">Description</Label>
        <Textarea
          id="recipe-description"
          placeholder="What makes this recipe special?"
          aria-invalid={!!errors.description}
          {...register("description")}
        />
        {errors.description && (
          <p className="text-destructive text-sm">
            {errors.description.message}
          </p>
        )}
      </div>

      <div className="grid gap-3 sm:grid-cols-3">
        <div className="flex flex-col gap-1">
          <Label htmlFor="recipe-serving-size">Servings</Label>
          <Input
            id="recipe-serving-size"
            type="number"
            min={1}
            step={1}
            aria-invalid={!!errors.servingSize}
            {...register("servingSize", { valueAsNumber: true })}
          />
          {errors.servingSize && (
            <p className="text-destructive text-sm">
              {errors.servingSize.message}
            </p>
          )}
        </div>

        <div className="flex flex-col gap-1">
          <Label htmlFor="recipe-preparation-time">Preparation (min)</Label>
          <Input
            id="recipe-preparation-time"
            type="number"
            min={0}
            step={1}
            aria-invalid={!!errors.preparationTime}
            {...register("preparationTime", { valueAsNumber: true })}
          />
          {errors.preparationTime && (
            <p className="text-destructive text-sm">
              {errors.preparationTime.message}
            </p>
          )}
        </div>

        <div className="flex flex-col gap-1">
          <Label htmlFor="recipe-cooking-time">Cooking (min)</Label>
          <Input
            id="recipe-cooking-time"
            type="number"
            min={0}
            step={1}
            aria-invalid={!!errors.cookingTime}
            {...register("cookingTime", { valueAsNumber: true })}
          />
          {errors.cookingTime && (
            <p className="text-destructive text-sm">
              {errors.cookingTime.message}
            </p>
          )}
        </div>
      </div>

      <div className="grid gap-3 sm:grid-cols-2">
        <div className="flex flex-col gap-1">
          <Label htmlFor="recipe-level">Difficulty</Label>
          <Controller
            control={control}
            name="level"
            render={({ field }) => (
              <Select<DifficultyLevel>
                items={levelOptions}
                value={field.value}
                onValueChange={(value) => {
                  if (value !== null) field.onChange(value);
                }}
              >
                <SelectTrigger
                  id="recipe-level"
                  type="button"
                  className="w-full"
                  aria-invalid={!!errors.level}
                >
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {levelOptions.map((option) => (
                    <SelectItem key={option.value} value={option.value}>
                      {option.label}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            )}
          />
          {errors.level && (
            <p className="text-destructive text-sm">{errors.level.message}</p>
          )}
        </div>

        <div className="flex flex-col gap-1">
          <Label htmlFor="recipe-tags">Tags</Label>
          <Controller
            control={control}
            name="tags"
            render={({ field }) => (
              <TagsInput
                id="recipe-tags"
                value={field.value ?? []}
                onChange={field.onChange}
              />
            )}
          />
          {errors.tags && (
            <p className="text-destructive text-sm">{errors.tags.message}</p>
          )}
        </div>
      </div>
    </section>
  );
};

export default RecipeFields;
