import { Alert, Button, Group, Text } from "@mantine/core";
import { IconAlertTriangle } from "@tabler/icons-react";
import { SetWritesEnabled } from "../../wailsjs/go/main/App";
import { useAppStore } from "../store/appStore";

/** Shown for as long as writes are enabled, naming the device they go to. */
export function WritesBanner() {
  const writesEnabled = useAppStore((s) => s.writesEnabled);
  const host = useAppStore((s) => s.host);
  const port = useAppStore((s) => s.port);
  const unit = useAppStore((s) => s.unit);

  if (!writesEnabled) return null;
  return (
    <Alert color="red" variant="filled" icon={<IconAlertTriangle />} mb="md">
      <Group justify="space-between">
        <Text size="sm">
          Writes enabled to {host}:{port} unit {unit}. Every write still asks
          you to confirm it.
        </Text>
        <Button
          size="xs"
          variant="white"
          color="red"
          onClick={() => SetWritesEnabled(false)}
        >
          Turn off
        </Button>
      </Group>
    </Alert>
  );
}
