import { useState } from "react";
import {
  ActionIcon,
  Button,
  Divider,
  Group,
  Stack,
  Text,
  Title,
} from "@mantine/core";
import { IconCirclePlus, IconX } from "@tabler/icons-react";
import { ReadTable } from "./ReadTable";
import { WriteTable } from "./WriteTable";

enum GroupType {
  read = "Address group",
  write = "Raw write",
}

interface GroupItem {
  type: GroupType;
  id: number;
}

/** Address groups (exact address-range reads) and raw writes, as before Maps. */
export default function ReadsView() {
  const [nextId, setNextId] = useState(2);
  const [groups, setGroups] = useState<GroupItem[]>([
    { type: GroupType.read, id: 1 },
  ]);

  const addGroup = (type: GroupType) => {
    setGroups((g) => [...g, { type, id: nextId }]);
    setNextId((i) => i + 1);
  };

  return (
    <Stack>
      <Title order={4}>Address groups</Title>
      {groups.map((g) => (
        <Stack key={g.id} gap="xs">
          <Group>
            <Text fw={700}>{g.type}</Text>
            <ActionIcon
              color="gray"
              variant="subtle"
              radius="xl"
              aria-label={`Remove ${g.type}`}
              onClick={() =>
                setGroups((all) => all.filter((x) => x.id !== g.id))
              }
            >
              <IconX size={14} />
            </ActionIcon>
          </Group>
          {g.type === GroupType.read ? <ReadTable /> : <WriteTable />}
          <Divider />
        </Stack>
      ))}
      <Group justify="center">
        <Button
          onClick={() => addGroup(GroupType.read)}
          variant="subtle"
          color="gray"
          size="xs"
        >
          <IconCirclePlus /> Address group
        </Button>
        <Button
          onClick={() => addGroup(GroupType.write)}
          variant="subtle"
          color="gray"
          size="xs"
        >
          <IconCirclePlus /> Raw write
        </Button>
      </Group>
    </Stack>
  );
}
