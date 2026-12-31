import IngredientsTable from "./IngredientsTable";
import IngredientsOptions from "./IngredientsOptions";
import useIngredients from "../hooks/useIngredients";

// The page loads only the ingredients. Each accordion fetches its own offers
// when it opens (and prefetches them on row hover), so the offers catalog no
// longer travels with the page.
const IngredientsPage = () => {
  const { ingredients, isLoading, isFetching, error, refetch } =
    useIngredients();

  return (
    <main className="container-options">
      <div>
        <IngredientsTable
          data={ingredients}
          isLoading={isLoading}
          isFetching={isFetching}
          error={error}
          onRetry={() => void refetch()}
        />
      </div>
      <IngredientsOptions />
    </main>
  );
};

export default IngredientsPage;
