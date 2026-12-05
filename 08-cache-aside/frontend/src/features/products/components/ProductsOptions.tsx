import { ButtonGroup } from "@/components/ui/button-group";
import ProductDialog from "./ProductDialog";
import { Button } from "@/components/ui/button";
import ProductExportDialog from "./ProductExportDialog";

const ProductsOptions = () => {
  return (
    <ButtonGroup orientation="vertical" className="h-fit">
      <ProductDialog />

      <ProductExportDialog
        trigger={
          <Button type="button" variant="outline" className="px-0">
            Export
          </Button>
        }
      ></ProductExportDialog>
    </ButtonGroup>
  );
};

export default ProductsOptions;
