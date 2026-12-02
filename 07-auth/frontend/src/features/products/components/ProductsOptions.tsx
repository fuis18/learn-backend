import { ButtonGroup } from "@/components/ui/button-group";
import ProductDialog from "./ProductDialog";
import { Button } from "@/components/ui/button";
import ProductImportDialog from "./ProductImportDialog";
import ProductExportDialog from "./ProductExportDialog";

interface ProductsOptionsProps {
  loadProducts: () => Promise<void>;
}

const ProductsOptions = ({ loadProducts }: ProductsOptionsProps) => {
  return (
    <ButtonGroup orientation="vertical" className="h-fit">
      <ProductDialog />

      <ProductImportDialog
        onImportSuccess={loadProducts}
        trigger={
          <Button type="button" variant="outline" className="px-0">
            Import
          </Button>
        }
      ></ProductImportDialog>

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
