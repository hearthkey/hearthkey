import { useSyncExternalStore } from 'react';

/** Which devtools panel is open in the shell's bottom drawer, if any. */
export type DevtoolsPanel = 'router' | 'query' | null;

let current: DevtoolsPanel = null;
const listeners = new Set<() => void>();

function subscribe(l: () => void) {
  listeners.add(l);
  return () => listeners.delete(l);
}

export function useDevtoolsPanel(): DevtoolsPanel {
  return useSyncExternalStore(
    subscribe,
    () => current,
    () => current,
  );
}

/** Opens a panel, or closes it when it is already the open one. */
export function toggleDevtoolsPanel(panel: Exclude<DevtoolsPanel, null>) {
  current = current === panel ? null : panel;
  for (const l of listeners) l();
}

export function closeDevtoolsPanel() {
  current = null;
  for (const l of listeners) l();
}
