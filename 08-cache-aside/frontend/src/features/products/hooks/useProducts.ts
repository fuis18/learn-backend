import { useQuery, useQueryClient } from "@tanstack/react-query";
import { listProducts } from "../api/products.api";
import type { Product } from "../types/products.types";

const EMPTY_PRODUCTS: Product[] = [];

const useProducts = () => {
  const queryClient = useQueryClient();

  const { data, isLoading, isFetching, error, refetch } = useQuery({
    queryKey: ["products"],
    queryFn: listProducts,
  });

  // Refetch the ["products"] query after a mutation (import, create, delete).
  const reloadAll = async () => {
    await queryClient.invalidateQueries({ queryKey: ["products"] });
  };

  return {
    // data
    products: data ?? EMPTY_PRODUCTS,
    isLoading,
    isFetching,
    error,
    // actions
    reloadAll,
    refetch,
  };
};
export default useProducts;
