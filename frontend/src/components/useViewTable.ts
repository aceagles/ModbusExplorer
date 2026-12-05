import { useEffect, useState } from "react";
import { ReadEntries } from "../../wailsjs/go/main/App";
import { main } from "../../wailsjs/go/models";
import { useAppStore, type View } from "../store/appStore";
import { errorText, RATES } from "../format";

type Values = Record<string, main.EntryValue>;

async function fetchValues(entries: string[]): Promise<Values> {
  const got = await ReadEntries(entries);
  return Object.fromEntries(got.map((v) => [v.Name, v]));
}

/**
 * Polls a View's Entries through the backend's read planner and holds the
 * latest values. Polling stops while disconnected, while the rate is None
 * and while a write dialog is open, so a value does not change under the
 * person deciding what to write.
 */
export function useViewTable(view: View) {
  const connected = useAppStore((s) => s.connected);
  const updateView = useAppStore((s) => s.updateView);
  const [values, setValues] = useState<Values>({});
  const [error, setError] = useState("");
  const [writing, setWriting] = useState<main.EntryValue | null>(null);
  const { entries, rate } = view;

  const readNow = () => {
    if (entries.length === 0) return;
    fetchValues(entries)
      .then((v) => {
        setValues(v);
        setError("");
      })
      .catch((err) => setError(errorText(err)));
  };

  useEffect(() => {
    const ms = RATES[rate] ?? 0;
    if (!connected || ms === 0 || writing || entries.length === 0) return;
    let live = true;
    const tick = () =>
      fetchValues(entries)
        .then((v) => {
          if (!live) return;
          setValues(v);
          setError("");
        })
        .catch((err) => live && setError(errorText(err)));
    tick();
    const timer = setInterval(tick, ms);
    return () => {
      live = false;
      clearInterval(timer);
    };
  }, [connected, rate, entries, writing]);

  const handleRemove = (name: string) =>
    updateView(view.id, { entries: entries.filter((e) => e !== name) });
  const handleRate = (next: string) => updateView(view.id, { rate: next });
  const handleTitle = (title: string) => updateView(view.id, { title });
  const handleWriteDone = () => {
    setWriting(null);
    readNow();
  };

  return {
    values,
    error,
    writing,
    setWriting,
    readNow,
    handleRemove,
    handleRate,
    handleTitle,
    handleWriteDone,
  };
}
