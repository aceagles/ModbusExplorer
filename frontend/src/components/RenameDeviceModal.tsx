import { useState } from "react";
import { Button, Group, Modal, Stack, TextInput } from "@mantine/core";

interface RenameDeviceModalProps {
  name: string;
  onRename: (name: string) => void;
  onClose: () => void;
}

/** Renames a Saved device. Its Views move with it. */
export function RenameDeviceModal({
  name,
  onRename,
  onClose,
}: RenameDeviceModalProps) {
  const [value, setValue] = useState(name);
  const valid = value.trim() !== "";
  return (
    <Modal opened onClose={onClose} title="Rename device" centered>
      <Stack>
        <TextInput
          label="Name"
          value={value}
          onChange={(e) => setValue(e.currentTarget.value)}
          onKeyDown={(e) =>
            e.key === "Enter" && valid ? onRename(value.trim()) : null
          }
          data-autofocus
        />
        <Group justify="flex-end">
          <Button variant="default" onClick={onClose}>
            Cancel
          </Button>
          <Button disabled={!valid} onClick={() => onRename(value.trim())}>
            Rename
          </Button>
        </Group>
      </Stack>
    </Modal>
  );
}
