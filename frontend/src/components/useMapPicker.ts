import { useEffect, useState } from "react";
import { notifications } from "@mantine/notifications";
import {
  CloseMap,
  MapFiles,
  OpenMapDialog,
  UseMap,
} from "../../wailsjs/go/main/App";
import { useAppStore } from "../store/appStore";
import { errorText } from "../format";

function reportWarnings(file: string, warnings: string[] | undefined) {
  if (warnings && warnings.length > 0) {
    notifications.show({
      color: "yellow",
      title: `${file}: ${warnings.length} warning(s)`,
      message: warnings.slice(0, 5).join("\n"),
      autoClose: 15000,
    });
  }
}

function reportError(err: unknown) {
  notifications.show({
    color: "red",
    title: "Map not loaded",
    message: errorText(err),
    autoClose: 20000,
  });
}

/** Lists the Maps folder and loads, opens or closes the session's Map. */
export function useMapPicker() {
  const map = useAppStore((s) => s.map);
  const refresh = useAppStore((s) => s.refresh);
  const [files, setFiles] = useState<string[]>([]);

  const loadFiles = () =>
    MapFiles()
      .then((f) => setFiles(f ?? []))
      .catch(() => setFiles([]));

  useEffect(() => {
    loadFiles();
  }, [map]);

  const handleOpen = async () => {
    try {
      const info = await OpenMapDialog();
      if (info) reportWarnings(info.File, info.Warnings);
      await refresh();
      await loadFiles();
    } catch (err) {
      reportError(err);
    }
  };

  const handleSelect = async (file: string | null) => {
    try {
      if (!file) {
        await CloseMap();
      } else {
        const info = await UseMap(file);
        reportWarnings(info.File, info.Warnings);
      }
      await refresh();
    } catch (err) {
      reportError(err);
    }
  };

  return { map, files, handleOpen, handleSelect };
}
