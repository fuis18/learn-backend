import type {
  Ingredient,
  IngredientFormValue,
  IngredientInput,
  Recipe,
  RecipeFormValues,
  RecipeInput,
  Step,
  StepFormValue,
  StepInput,
} from "../types/recipes.types";

let nextTemporaryId = -1;

/** Temporary ids for nested rows while the recipe has not been saved yet. */
export const createLocalId = () => nextTemporaryId--;

export const emptyIngredient = (): IngredientFormValue => ({
  id: createLocalId(),
  ingredientId: 0,
  quantity: 0,
  unitId: 0,
  notes: "",
  optional: false,
});

export const emptyStep = (): StepFormValue => ({
  id: createLocalId(),
  type: "instruction",
  instruction: "",
  subRecipeId: 0,
  durationMin: 0,
  notes: "",
});

const toFormIngredient = (ingredient: Ingredient): IngredientFormValue => ({
  id: ingredient.id,
  ingredientId: ingredient.ingredientId,
  quantity: ingredient.quantity,
  unitId: ingredient.unitId,
  notes: ingredient.notes ?? "",
  optional: ingredient.optional,
});

const toFormStep = (step: Step): StepFormValue =>
  step.type === "instruction"
    ? {
        id: step.id,
        type: "instruction",
        instruction: step.instruction,
        subRecipeId: 0,
        durationMin: step.durationMin,
        notes: step.notes ?? "",
      }
    : {
        id: step.id,
        type: "subrecipe",
        instruction: "",
        subRecipeId: step.subRecipeId,
        durationMin: step.durationMin ?? 0,
        notes: step.notes ?? "",
      };

export const recipeToFormValues = (recipe?: Recipe): RecipeFormValues => ({
  name: recipe?.name ?? "",
  description: recipe?.description ?? "",
  servingSize: recipe?.servingSize ?? 4,
  level: recipe?.level ?? "Easy",
  tags: recipe?.tags ?? [],
  ingredients: recipe?.ingredients.map(toFormIngredient) ?? [],
  steps: recipe?.steps.map(toFormStep) ?? [],
});

const optionalNotes = (notes: string) => {
  const trimmed = notes.trim();
  return trimmed.length > 0 ? trimmed : undefined;
};

const toIngredient = (ingredient: IngredientFormValue): IngredientInput => ({
  ingredientId: ingredient.ingredientId,
  quantity: ingredient.quantity,
  unitId: ingredient.unitId,
  notes: optionalNotes(ingredient.notes),
  optional: ingredient.optional,
});

const toStep = (step: StepFormValue): StepInput =>
  step.type === "instruction"
    ? {
        type: "instruction",
        instruction: step.instruction.trim(),
        durationMin: step.durationMin,
        notes: optionalNotes(step.notes),
      }
    : {
        type: "subrecipe",
        subRecipeId: step.subRecipeId,
        durationMin: step.durationMin > 0 ? step.durationMin : undefined,
        notes: optionalNotes(step.notes),
      };

export const formValuesToRecipe = (
  values: RecipeFormValues,
): RecipeInput => ({
  name: values.name.trim(),
  description: values.description.trim(),
  servingSize: values.servingSize,
  level: values.level,
  tags: [...new Set(values.tags.map((tag) => tag.trim()).filter(Boolean))],
  ingredients: values.ingredients.map(toIngredient),
  steps: values.steps.map(toStep),
});

/** The total duration of a recipe is decided by its steps: it is the sum
 * of the durationMin of every step. */
export const stepsTotalDuration = (steps: StepFormValue[]): number =>
  steps.reduce((total, step) => total + (step.durationMin || 0), 0);
