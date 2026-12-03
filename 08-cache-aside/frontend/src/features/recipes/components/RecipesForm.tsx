import { FormProvider, useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Button } from "@/components/ui/button";
import {
  recipeSchema,
  type RecipeFormValues,
  type RecipesFormProps,
} from "../types/recipes.types";
import { formValuesToRecipe, recipeToFormValues } from "../utils/recipeForm";
import RecipeFields from "./form/RecipeFields";
import IngredientsEditor from "./form/IngredientsEditor";
import StepsEditor from "./form/StepsEditor";

const RecipesForm = ({
  recipe,
  recipes,

  onSubmit,
  onCancel,
}: RecipesFormProps) => {
  const form = useForm<RecipeFormValues>({
    resolver: zodResolver(recipeSchema),
    defaultValues: recipeToFormValues(recipe),
    mode: "onBlur",
  });

  const isEdit = !!recipe;

  const handleSubmit = async (values: RecipeFormValues) => {
    await onSubmit(formValuesToRecipe(values));
  };

  const handleCancel = () => {
    form.reset(recipeToFormValues(recipe));
    onCancel();
  };

  return (
    <Card className="xl:sticky xl:top-4 xl:max-h-[calc(100vh-3rem)]">
      <CardHeader>
        <CardTitle>{isEdit ? "Edit recipe" : "New recipe"}</CardTitle>
        <CardDescription>
          {isEdit
            ? "Update the recipe details on the left; the table refreshes as you save."
            : "Fill in the details to add a recipe to the list."}
        </CardDescription>
      </CardHeader>

      <CardContent className="min-h-0 flex-1 overflow-y-auto">
        <FormProvider {...form}>
          <form
            onSubmit={form.handleSubmit(handleSubmit)}
            className="space-y-5"
            noValidate
          >
            <RecipeFields />
            <IngredientsEditor />
            <StepsEditor recipes={recipes} currentRecipeId={recipe?.id} />

            <div className="flex flex-wrap gap-2 border-t pt-4">
              <Button type="submit">
                {isEdit ? "Save changes" : "Create recipe"}
              </Button>
              <Button type="button" variant="outline" onClick={handleCancel}>
                Cancel
              </Button>
            </div>
          </form>
        </FormProvider>
      </CardContent>
    </Card>
  );
};

export default RecipesForm;
