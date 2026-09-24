import { useEffect, useSyncExternalStore } from 'react';
import type { ReactNode } from 'react';

/** One step in the header's path. Without `onSelect` or `menu` it is plain text. */
export interface Crumb {
  label: ReactNode;
  onSelect?: () => void;
  /**
   * A menu this crumb opens: the shell renders the crumb as the trigger of a
   * `DropdownMenu` whose content this is. The project crumb is one.
   */
  menu?: ReactNode;
}

export interface HeaderState {
  crumbs: Crumb[];
  /** Page-level controls shown in the header beside the path. */
  actions: ReactNode;
}

const empty: HeaderState = { crumbs: [], actions: null };
let leading: Crumb | null = null;
let page: HeaderState = empty;
let current = empty;
const listeners = new Set<() => void>();

function recompute() {
  current = {
    crumbs: leading ? [leading, ...page.crumbs] : page.crumbs,
    actions: page.actions,
  };
  for (const l of listeners) l();
}

function subscribe(l: () => void) {
  listeners.add(l);
  return () => listeners.delete(l);
}

/** Read by the shell. */
export function useHeaderState(): HeaderState {
  return useSyncExternalStore(
    subscribe,
    () => current,
    () => current,
  );
}

/**
 * Called by a page to own the header while it is mounted: the path shown as
 * breadcrumbs and any controls that belong beside it. Cleared on unmount.
 * Pass a memoised `crumbs` array (or a module constant) so the store is only
 * written when the path changes.
 */
export function useHeader(crumbs: Crumb[], actions: ReactNode = null) {
  useEffect(() => {
    page = { crumbs, actions };
    recompute();
  }, [crumbs, actions]);
  useEffect(
    () => () => {
      page = empty;
      recompute();
    },
    [],
  );
}

/**
 * Called by a layout route to put one crumb in front of every page under it,
 * so the pages themselves stay unaware of it. The project layout supplies the
 * project crumb this way. Memoise the crumb.
 */
export function useLeadingCrumb(crumb: Crumb) {
  useEffect(() => {
    leading = crumb;
    recompute();
  }, [crumb]);
  useEffect(
    () => () => {
      leading = null;
      recompute();
    },
    [],
  );
}
