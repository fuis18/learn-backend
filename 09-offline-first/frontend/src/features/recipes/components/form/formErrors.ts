import type { FieldErrors } from "react-hook-form";
import type { RecipeFormValues } from "../../types/recipes.types";

interface ErrorLike {
  message?: string;
}

/**
 * React Hook Form nests errors by path, so nested field arrays need a small
 * lookup helper instead of the strongly typed `errors.someField` accessor.
 */
export const getNestedError = (
  errors: FieldErrors<RecipeFormValues>,
  path: string,
): ErrorLike | undefined => {
  let current: unknown = errors;

  for (const key of path.split(".")) {
    if (!current || typeof current !== "object" || !(key in current)) {
      return undefined;
    }
    current = (current as Record<string, unknown>)[key];
  }

  return current as ErrorLike | undefined;
};
