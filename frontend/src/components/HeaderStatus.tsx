import { Badge, Group, Text } from "@mantine/core";
import { useAppStore } from "../store/appStore";

/** Connection, Map and write state, always in words as well as colour. */
export function HeaderStatus() {
  const connected = useAppStore((s) => s.connected);
  const writesEnabled = useAppStore((s) => s.writesEnabled);
  const device = useAppStore((s) => s.device);
  const host = useAppStore((s) => s.host);
  const port = useAppStore((s) => s.port);
  const unit = useAppStore((s) => s.unit);
  const map = useAppStore((s) => s.map);

  if (!connected) {
    return (
      <Badge color="gray" variant="outline">
        Disconnected
      </Badge>
    );
  }
  return (
    <Group gap="xs" wrap="nowrap">
      <Text size="sm" truncate maw={360}>
        {device ? `${device} · ` : ""}
        {host}:{port} · unit {unit}
        {map ? ` · ${map.Device}` : ""}
      </Text>
      {writesEnabled ? (
        <Badge color="red">Writes enabled</Badge>
      ) : (
        <Badge color="green" variant="light">
          Read-only
        </Badge>
      )}
    </Group>
  );
}
