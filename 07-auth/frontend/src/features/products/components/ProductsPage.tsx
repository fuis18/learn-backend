import ProductsTable from "./ProductsTable";
import ProductsOptions from "./ProductsOptions";
import useProducts from "../hooks/useProducts";

const ProductsPage = () => {
  const { products, isLoading, isFetching, error, reloadAll, refetch } =
    useProducts();

  return (
    <main className="container-options">
      <div>
        <ProductsTable
          data={products}
          isLoading={isLoading}
          isFetching={isFetching}
          error={error}
          onRetry={() => void refetch()}
        />
      </div>
      <ProductsOptions loadProducts={reloadAll} />
    </main>
  );
};

export default ProductsPage;
