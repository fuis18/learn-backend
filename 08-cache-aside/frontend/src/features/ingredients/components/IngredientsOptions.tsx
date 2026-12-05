import { ButtonGroup } from "@/components/ui/button-group";
import { Button } from "@/components/ui/button";
import IngredientDialog from "./IngredientDialog";
import IngredientImportDialog from "./IngredientImportDialog";
import type { Ingredient } from "../types/ingredients.types";

interface IngredientsOptionsProps {
  data: Ingredient[];
  loadIngredients: () => Promise<void>;
}

const IngredientsOptions = ({ data, loadIngredients }: IngredientsOptionsProps) => {
  return (
    <ButtonGroup orientation="vertical" className="h-fit">
      <IngredientDialog />

      <IngredientImportDialog
        currentData={data}
        onImportSuccess={loadIngredients}
        trigger={
          <Button type="button" variant="outline" className="px-0">
            Import
          </Button>
        }
      />
    </ButtonGroup>
  );
};

export default IngredientsOptions;
