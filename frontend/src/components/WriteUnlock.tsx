import { useState } from "react";
import { Button, Group, Modal, Stack, Switch, Text } from "@mantine/core";
import { notifications } from "@mantine/notifications";
import { SetWritesEnabled } from "../../wailsjs/go/main/App";
import { useAppStore } from "../store/appStore";
import { errorText } from "../format";

/**
 * The Write unlock. Turning writes on is a deliberate, confirmed act for
 * this connection only; it is never saved, and reconnecting turns it off.
 */
export function WriteUnlock() {
  const connected = useAppStore((s) => s.connected);
  const writesEnabled = useAppStore((s) => s.writesEnabled);
  const host = useAppStore((s) => s.host);
  const port = useAppStore((s) => s.port);
  const unit = useAppStore((s) => s.unit);
  const [asking, setAsking] = useState(false);

  const setEnabled = (on: boolean) =>
    SetWritesEnabled(on).catch((err) =>
      notifications.show({
        color: "red",
        title: "Writes",
        message: errorText(err),
      }),
    );

  const handleToggle = (on: boolean) =>
    on ? setAsking(true) : setEnabled(false);

  return (
    <>
      <Switch
        label="Enable writes"
        description={writesEnabled ? "Writes on for this session" : "Read-only"}
        color="red"
        checked={writesEnabled}
        disabled={!connected}
        onChange={(e) => handleToggle(e.currentTarget.checked)}
      />
      <Modal
        opened={asking}
        onClose={() => setAsking(false)}
        title="Enable writes?"
        centered
      >
        <Stack>
          <Text>
            Writes will go to live equipment at{" "}
            <strong>
              {host}:{port} unit {unit}
            </strong>{" "}
            until you turn this off or disconnect. Every write still asks you to
            confirm it.
          </Text>
          <Group justify="flex-end">
            <Button variant="default" onClick={() => setAsking(false)}>
              Stay read-only
            </Button>
            <Button
              color="red"
              onClick={() => {
                setAsking(false);
                setEnabled(true);
              }}
            >
              Enable writes
            </Button>
          </Group>
        </Stack>
      </Modal>
    </>
  );
}
