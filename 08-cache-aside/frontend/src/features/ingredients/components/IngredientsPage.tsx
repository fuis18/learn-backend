import IngredientsTable from "./IngredientsTable";
import IngredientsOptions from "./IngredientsOptions";
import useIngredients from "../hooks/useIngredients";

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
