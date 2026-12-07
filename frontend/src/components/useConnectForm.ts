import { useEffect, useState } from "react";
import { notifications } from "@mantine/notifications";
import { Connect, Disconnect, SetUnitId } from "../../wailsjs/go/main/App";
import { useAppStore } from "../store/appStore";
import { errorText } from "../format";

/** Manual connection: host, port and unit ID, and the connect action. */
export function useConnectForm() {
  const connected = useAppStore((s) => s.connected);
  const refresh = useAppStore((s) => s.refresh);
  const [host, setHost] = useState("");
  const [port, setPort] = useState<string | number>(502);
  const [unit, setUnit] = useState<string | number>(1);
  const [busy, setBusy] = useState(false);
  const liveHost = useAppStore((s) => s.host);
  const livePort = useAppStore((s) => s.port);
  const liveUnit = useAppStore((s) => s.unit);

  // A Saved device or --connect connects without this form, so mirror the
  // live connection into it; otherwise the fields show stale defaults.
  useEffect(() => {
    if (!connected) return;
    setHost(liveHost);
    setPort(livePort);
    setUnit(liveUnit);
  }, [connected, liveHost, livePort, liveUnit]);

  const handleConnect = async () => {
    if (!host.trim()) {
      notifications.show({
        color: "red",
        title: "Connect",
        message: "Enter an IP address.",
      });
      return;
    }
    setBusy(true);
    try {
      await Connect(host.trim(), Number(port), Number(unit));
      await refresh();
      notifications.show({
        title: "Connected",
        message: "Read-only until you enable writes.",
      });
    } catch (err) {
      notifications.show({
        color: "red",
        title: "Failed to connect",
        message: errorText(err),
        autoClose: 20000,
      });
    } finally {
      setBusy(false);
    }
  };

  const handleDisconnect = async () => {
    await Disconnect();
    await refresh();
  };

  // Changing the unit ID on a live connection takes effect on blur, not per keystroke.
  const handleUnitCommit = () => {
    // Blur alone must not move a live connection to another unit.
    if (!connected || Number(unit) === liveUnit) return;
    SetUnitId(Number(unit))
      .then(refresh)
      .catch((err) =>
        notifications.show({
          color: "red",
          title: "Unit ID",
          message: errorText(err),
        }),
      );
  };

  return {
    connected,
    host,
    setHost,
    port,
    setPort,
    unit,
    setUnit,
    busy,
    handleConnect,
    handleDisconnect,
    handleUnitCommit,
  };
}
