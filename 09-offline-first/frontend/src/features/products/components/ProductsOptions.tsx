import { ButtonGroup } from "@/components/ui/button-group";
import ProductDialog from "./ProductDialog";
import { Button } from "@/components/ui/button";
import ProductExportDialog from "./ProductExportDialog";
import ProductImportDialog from "./ProductImportDialog";
import type { Product } from "../types/products.types";

interface ProductsOptionsProps {
  products: Product[];
  reloadAll: () => Promise<void>;
}

const ProductsOptions = ({ products, reloadAll }: ProductsOptionsProps) => {
  return (
    <ButtonGroup orientation="vertical" className="h-fit">
      <ProductDialog />

      <ProductImportDialog
        currentData={products}
        onImportSuccess={() => void reloadAll()}
        trigger={
          <Button type="button" variant="outline" className="px-0">
            Import
          </Button>
        }
      />

      <ProductExportDialog
        trigger={
          <Button type="button" variant="outline" className="px-0">
            Export
          </Button>
        }
      />
    </ButtonGroup>
  );
};

export default ProductsOptions;
