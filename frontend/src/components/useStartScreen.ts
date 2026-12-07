import { useEffect, useState } from "react";
import { notifications } from "@mantine/notifications";
import {
  ConnectDevice,
  DeleteDevice,
  ListDevices,
  SaveDevice,
  TakeLaunchDevice,
} from "../../wailsjs/go/main/App";
import { main } from "../../wailsjs/go/models";
import { useAppStore } from "../store/appStore";
import { errorText } from "../format";
import { EventsOn } from "../../wailsjs/runtime/runtime";

/**
 * Connects to a Saved device, loads its Map and Views, and reports a
 * warning or failure as a notification.
 */
async function connectSaved(name: string, refresh: () => Promise<void>) {
  try {
    const res = await ConnectDevice(name);
    await refresh();
    if (res.Warning) {
      notifications.show({
        color: "yellow",
        title: name,
        message: res.Warning,
        autoClose: 15000,
      });
    }
  } catch (err) {
    notifications.show({
      color: "red",
      title: `Could not connect to ${name}`,
      message: errorText(err),
      autoClose: 20000,
    });
  }
}

/** Saved devices for the start screen, and connect / rename / delete. */
export function useStartScreen() {
  const refresh = useAppStore((s) => s.refresh);
  const [devices, setDevices] = useState<main.Device[]>([]);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState("");
  const [renaming, setRenaming] = useState<main.Device | null>(null);

  const load = () =>
    ListDevices()
      .then((d) => {
        setDevices(d ?? []);
        setError("");
      })
      .catch((err) => setError(errorText(err)));

  useEffect(() => {
    load();
    return EventsOn("devicesChanged", load);
  }, []);

  // A device named with --connect at launch is connected once, as if its
  // card's Connect had been pressed.
  useEffect(() => {
    TakeLaunchDevice()
      .then((name) => (name ? connectSaved(name, refresh) : undefined))
      .catch(() => undefined);
  }, [refresh]);

  const handleConnect = async (name: string) => {
    setBusy(name);
    await connectSaved(name, refresh);
    setBusy("");
  };

  const handleRename = async (newName: string) => {
    if (!renaming) return;
    try {
      await SaveDevice(
        renaming.Name,
        main.Device.createFrom({ ...renaming, Name: newName }),
      );
      setRenaming(null);
      await load();
    } catch (err) {
      notifications.show({
        color: "red",
        title: "Rename",
        message: errorText(err),
      });
    }
  };

  const handleDelete = async (name: string) => {
    try {
      await DeleteDevice(name);
      await load();
    } catch (err) {
      notifications.show({
        color: "red",
        title: "Delete",
        message: errorText(err),
      });
    }
  };

  return {
    devices,
    error,
    busy,
    renaming,
    setRenaming,
    handleConnect,
    handleRename,
    handleDelete,
  };
}
