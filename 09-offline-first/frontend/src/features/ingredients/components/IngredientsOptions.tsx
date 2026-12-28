import { ButtonGroup } from "@/components/ui/button-group";
import IngredientDialog from "./IngredientDialog";

const IngredientsOptions = () => {
  return (
    <ButtonGroup orientation="vertical" className="h-fit">
      <IngredientDialog />
    </ButtonGroup>
  );
};

export default IngredientsOptions;
