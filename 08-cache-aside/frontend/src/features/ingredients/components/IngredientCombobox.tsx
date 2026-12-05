import {
  Combobox,
  ComboboxContent,
  ComboboxInput,
  ComboboxItem,
  ComboboxList,
} from "@/components/ui/combobox";
import {
  getIngredientByLike,
  getIngredientByName,
} from "../api/ingredients.api";
import type { Ingredient } from "../types/ingredients.types";
import { useEffect, useRef, useState } from "react";

/**
 * Form-friendly ingredient picker built on the same lookup pattern as the
 * registry's NameRow: the user types a name, the dropdown shows live matches
 * fetched from GET /api/ingredients?like=, and pressing Enter on an empty
 * dropdown falls back to an exact match via GET /api/ingredients?name=.
 *
 * Unlike NameRow, the form field is the ingredient id (a number), not the
 * name text. The input shows the selected ingredient's name when the user is
 * not actively searching, and switches to the search query while typing.
 */
export interface IngredientComboboxProps {
  /** Selected ingredient id. 0 means "no selection". */
  value: number;
  /** Name to display when an ingredient is selected and the user is not typing. */
  selectedName?: string;
  disabled?: boolean;
  placeholder?: string;
  ariaLabel?: string;
  ariaInvalid?: boolean;
  /** Fired when the user picks an ingredient (from the list or an exact Enter match). */
  onChange: (ingredient: Ingredient) => void;
  /** Fired when a lookup request fails. */
  onError?: (err: unknown) => void;
}

const IngredientCombobox = ({
  value,
  selectedName,
  disabled = false,
  placeholder = "Search an ingredient",
  ariaLabel,
  ariaInvalid = false,
  onChange,
  onError,
}: IngredientComboboxProps) => {
  const [items, setItems] = useState<Ingredient[]>([]);
  const [query, setQuery] = useState("");

  // Keep the latest error handler without re-running the lookup effect on
  // every render (the parent recreates the callback each time).
  const onErrorRef = useRef(onError);
  onErrorRef.current = onError;

  const displayName = value > 0 ? (selectedName ?? "") : "";
  const displayValue = query !== "" ? query : displayName;

  // Server-side search. Three deliberate rules, learned the hard way:
  //
  // 1. The lookup is debounced: a burst of keystrokes becomes one request.
  // 2. Only the timer is cancelled on the next keystroke, never the response:
  //    discarding an in-flight answer is what made the dropdown go blank on
  //    the second letter (the fetch had not landed yet). A result for the
  //    previous query that arrives late is still better than an empty list:
  //    it is replaced the moment the newer answer lands.
  // 3. A response is skipped only when a NEWER response already landed
  //    (out-of-order network), so a slow answer cannot overwrite a fresh one.
  //
  // The combobox itself does not re-filter client-side (filter={null}): the
  // server already filtered by name, and Base UI's default filter matches
  // against the whole JSON of the object, which both hides real matches and
  // keeps non-matches (key names like "pricePerUnit" contain "rice").
  const seqRef = useRef(0);
  const lastAppliedRef = useRef(0);

  useEffect(() => {
    if (query === "") {
      setItems([]);
      lastAppliedRef.current = 0;
      return;
    }

    const seq = ++seqRef.current;
    const timer = setTimeout(() => {
      getIngredientByLike(query)
        .then((next) => {
          if (seq >= lastAppliedRef.current) {
            lastAppliedRef.current = seq;
            setItems(next);
          }
        })
        .catch((err) => {
          if (seq >= lastAppliedRef.current) onErrorRef.current?.(err);
        });
    }, 250);

    return () => {
      clearTimeout(timer);
    };
  }, [query]);

  const confirmIngredient = (item: Ingredient) => {
    onChange(item);
    setQuery("");
    setItems([]);
  };

  return (
    <Combobox items={items} filter={null}>
      <ComboboxInput
        value={displayValue}
        disabled={disabled}
        aria-label={ariaLabel}
        aria-invalid={ariaInvalid}
        placeholder={value > 0 ? undefined : placeholder}
        onFocus={(e) => e.currentTarget.select()}
        onBlur={() => setQuery("")}
        onChange={(e) => setQuery(e.target.value)}
        onKeyDown={async (e) => {
          if (e.key !== "Enter") return;
          e.preventDefault();

          if (query === "") return;
          // While suggestions are visible the user should pick one.
          if (items.length > 0) return;

          try {
            const exact = await getIngredientByName(query);
            if (exact) confirmIngredient(exact);
          } catch (err) {
            onErrorRef.current?.(err);
          }
        }}
      />
      <ComboboxContent>
        <ComboboxList>
          {(item: Ingredient) => (
            <ComboboxItem
              key={item.id}
              value={item.name}
              onClick={() => confirmIngredient(item)}
            >
              <div className="flex justify-between w-full">
                <span>{item.name}</span>
                <span className="text-muted-foreground">
                  {item.unit.abbreviation}
                </span>
              </div>
            </ComboboxItem>
          )}
        </ComboboxList>
      </ComboboxContent>
    </Combobox>
  );
};

export default IngredientCombobox;
