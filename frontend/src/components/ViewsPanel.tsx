import { Button, Group, Stack, Title } from "@mantine/core";
import { IconCirclePlus } from "@tabler/icons-react";
import { useAppStore } from "../store/appStore";
import { ViewTable } from "./ViewTable";

/** The current device's Views, each polled on its own. */
export function ViewsPanel() {
  const views = useAppStore((s) => s.views);
  const addView = useAppStore((s) => s.addView);

  return (
    <Stack>
      <Group justify="space-between">
        <Title order={4}>Views</Title>
        <Button
          size="xs"
          variant="subtle"
          leftSection={<IconCirclePlus size={16} />}
          onClick={() => addView()}
        >
          New view
        </Button>
      </Group>
      {views.map((v) => (
        <ViewTable key={v.id} view={v} />
      ))}
    </Stack>
  );
}
