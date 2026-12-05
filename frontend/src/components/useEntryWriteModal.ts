import { useState } from "react";
import { notifications } from "@mantine/notifications";
import { PreviewEntryWrite, WriteEntry } from "../../wailsjs/go/main/App";
import { main } from "../../wailsjs/go/models";
import { errorText } from "../format";

/**
 * State for writing one Entry: the typed value, its preview (the raw words
 * the backend would send) and the write itself. The backend refuses the
 * write while Read-only or when the Map marks the Entry read-only, so this
 * hook only reports those refusals.
 */
export function useEntryWriteModal(entry: string, onDone: () => void) {
  const [text, setText] = useState("");
  const [preview, setPreview] = useState<main.WritePreview | null>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  const handlePreview = async () => {
    setError("");
    try {
      setPreview(await PreviewEntryWrite(entry, text));
    } catch (err) {
      setPreview(null);
      setError(errorText(err));
    }
  };

  const handleConfirm = async () => {
    setBusy(true);
    try {
      await WriteEntry(entry, text);
      notifications.show({ title: "Written", message: `${entry} = ${text}` });
      setPreview(null);
      setText("");
      onDone();
    } catch (err) {
      setError(errorText(err));
      setPreview(null);
    } finally {
      setBusy(false);
    }
  };

  const handleCancelConfirm = () => setPreview(null);

  return {
    text,
    setText,
    preview,
    error,
    busy,
    handlePreview,
    handleConfirm,
    handleCancelConfirm,
  };
}
