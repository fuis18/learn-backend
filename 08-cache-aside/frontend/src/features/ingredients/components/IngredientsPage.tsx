import IngredientsTable from "./IngredientsTable";
import IngredientsOptions from "./IngredientsOptions";
import useIngredients from "../hooks/useIngredients";

// The page loads only the ingredients. Each accordion fetches its own
// presentations when it opens (and prefetches them on row hover), so the
// inventory catalog no longer travels with the page.
const IngredientsPage = () => {
  const { ingredients, isLoading, isFetching, error, reloadAll, refetch } =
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
      <IngredientsOptions data={ingredients} loadIngredients={reloadAll} />
    </main>
  );
};

export default IngredientsPage;
