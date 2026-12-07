import { useEffect, useState } from "react";
import { SearchMap } from "../../wailsjs/go/main/App";
import { main } from "../../wailsjs/go/models";
import { useAppStore } from "../store/appStore";
import { errorText } from "../format";

const DEBOUNCE_MS = 200;
const LIMIT = 100;
export const NEW_VIEW = "new";

/**
 * Searches the loaded Map as the user types (name, description, enum and
 * bit names, or a decimal / 0x address) and adds a result to a View.
 */
export function useSearchPanel() {
  const map = useAppStore((s) => s.map);
  const views = useAppStore((s) => s.views);
  const addEntryToView = useAppStore((s) => s.addEntryToView);
  const addView = useAppStore((s) => s.addView);
  const [query, setQuery] = useState("");
  const [results, setResults] = useState<main.EntryInfo[]>([]);
  const [error, setError] = useState("");
  const lastCreatedViewId = useAppStore((s) => s.lastCreatedViewId);
  // A pick remembers the newest View at the time it was made, so a View
  // created afterwards (by "New view" or by adding to a new view) becomes
  // the target without overriding a deliberate later pick.
  const [pick, setPick] = useState<{
    value: string;
    newest: number | null;
  }>({ value: "", newest: null });
  const target =
    lastCreatedViewId !== null && lastCreatedViewId !== pick.newest
      ? String(lastCreatedViewId)
      : pick.value;
  const setTarget = (value: string) =>
    setPick({ value, newest: lastCreatedViewId });

  useEffect(() => {
    if (!map) {
      setResults([]);
      return;
    }
    let live = true;
    const timer = setTimeout(() => {
      SearchMap(query, LIMIT)
        .then((r) => {
          if (!live) return;
          setResults(r ?? []);
          setError("");
        })
        .catch((err) => live && setError(errorText(err)));
    }, DEBOUNCE_MS);
    return () => {
      live = false;
      clearTimeout(timer);
    };
  }, [query, map]);

  const targetId = views.some((v) => String(v.id) === target)
    ? Number(target)
    : views[0]?.id;

  const handleAdd = (name: string) => {
    if (target === NEW_VIEW) {
      const id = addView();
      addEntryToView(name, id);
      setPick({ value: String(id), newest: id });
      return;
    }
    addEntryToView(name, targetId);
  };

  return {
    map,
    views,
    query,
    setQuery,
    results,
    error,
    target: target === NEW_VIEW ? NEW_VIEW : String(targetId ?? NEW_VIEW),
    setTarget,
    handleAdd,
  };
}
