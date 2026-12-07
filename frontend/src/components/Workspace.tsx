import { Divider, Stack } from "@mantine/core";
import { SearchPanel } from "./SearchPanel";
import { ViewsPanel } from "./ViewsPanel";
import ReadsView from "./ReadsView";
import { WritesBanner } from "./WritesBanner";

/** The connected screen: search the Map, Views, then Address groups. */
export function Workspace() {
  return (
    <Stack>
      <WritesBanner />
      <SearchPanel />
      <ViewsPanel />
      <Divider />
      <ReadsView />
    </Stack>
  );
}
