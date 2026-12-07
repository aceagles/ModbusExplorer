/**
 * Shared client state: connection, Write unlock, the loaded Map and the
 * current Saved device's Views. The Go backend is the source of truth for
 * connection and write state; this store mirrors it from backend events so
 * the header, navbar and main area agree. Views are owned here and saved to
 * the Saved device, debounced, whenever they change.
 */
import { create } from "zustand";
import {
  CurrentMap,
  GetWriteState,
  ListDevices,
  SaveDeviceViews,
} from "../../wailsjs/go/main/App";
import { main } from "../../wailsjs/go/models";
import { EventsOn } from "../../wailsjs/runtime/runtime";

/** One View: a titled list of Entry names polled at a refresh rate. */
export interface View {
  id: number;
  title: string;
  entries: string[];
  rate: string;
}

interface AppState {
  connected: boolean;
  writesEnabled: boolean;
  host: string;
  port: number;
  unit: number;
  device: string;
  map: main.MapInfo | null;
  views: View[];
  nextViewId: number;
  /** The View most recently made with addView; search adds go there next. */
  lastCreatedViewId: number | null;
  /** Re-read connection, Map and the device's Views from the backend. */
  refresh: () => Promise<void>;
  setViews: (views: main.ViewState[]) => void;
  addView: (title?: string) => number;
  removeView: (id: number) => void;
  updateView: (id: number, change: Partial<Omit<View, "id">>) => void;
  addEntryToView: (entry: string, viewId?: number) => void;
}

const SAVE_DELAY_MS = 500;
let saveTimer: ReturnType<typeof setTimeout> | undefined;

function scheduleSave(device: string, views: View[]) {
  if (!device) return;
  clearTimeout(saveTimer);
  saveTimer = setTimeout(() => {
    const payload = views.map((v) =>
      main.ViewState.createFrom({
        Title: v.title,
        Entries: v.entries,
        Rate: v.rate,
      }),
    );
    SaveDeviceViews(device, payload).catch(() => undefined);
  }, SAVE_DELAY_MS);
}

export const useAppStore = create<AppState>((set, get) => {
  const changeViews = (views: View[]) => {
    set({ views });
    scheduleSave(get().device, views);
  };

  return {
    connected: false,
    writesEnabled: false,
    host: "",
    port: 502,
    unit: 1,
    device: "",
    map: null,
    views: [],
    nextViewId: 1,
    lastCreatedViewId: null,

    refresh: async () => {
      const [ws, map] = await Promise.all([GetWriteState(), CurrentMap()]);
      const deviceChanged = ws.Device !== get().device;
      set({
        connected: ws.Connected,
        writesEnabled: ws.WritesEnabled,
        host: ws.Host,
        port: ws.Port,
        unit: ws.Unit,
        device: ws.Device,
        map: map ?? null,
      });
      // Only a change of device replaces the Views, so a refresh never
      // clobbers edits to the current device's Views.
      if (!deviceChanged || !ws.Device) return;
      const devices = await ListDevices();
      const d = devices.find((x) => x.Name === ws.Device);
      get().setViews(d?.Views ?? []);
    },

    setViews: (views) => {
      let id = get().nextViewId;
      set({
        views: views.map((v) => ({
          id: id++,
          title: v.Title,
          entries: v.Entries ?? [],
          rate: v.Rate || "1s",
        })),
        nextViewId: id,
      });
    },

    addView: (title) => {
      const id = get().nextViewId;
      set({ nextViewId: id + 1, lastCreatedViewId: id });
      changeViews([
        ...get().views,
        { id, title: title ?? `View ${id}`, entries: [], rate: "1s" },
      ]);
      return id;
    },

    removeView: (id) => changeViews(get().views.filter((v) => v.id !== id)),

    updateView: (id, change) =>
      changeViews(
        get().views.map((v) => (v.id === id ? { ...v, ...change } : v)),
      ),

    addEntryToView: (entry, viewId) => {
      let target = viewId ?? get().views[0]?.id;
      if (target === undefined) target = get().addView("View 1");
      changeViews(
        get().views.map((v) =>
          v.id === target && !v.entries.includes(entry)
            ? { ...v, entries: [...v.entries, entry] }
            : v,
        ),
      );
    },
  };
});

/** Subscribe the store to backend events. Returns an unsubscribe function. */
export function subscribeToBackend(): () => void {
  const store = useAppStore.getState;
  const offs = [
    EventsOn("setConnected", (connected: boolean) => {
      useAppStore.setState({ connected });
      store().refresh();
    }),
    EventsOn("writesEnabled", (writesEnabled: boolean) =>
      useAppStore.setState({ writesEnabled }),
    ),
    EventsOn("mapLoaded", (map: main.MapInfo | null) =>
      useAppStore.setState({ map }),
    ),
  ];
  store().refresh();
  return () => offs.forEach((off) => off());
}
