import { useEffect, useSyncExternalStore, type ReactNode } from 'react'

/** One step in the header's path. Without `onSelect` it is plain text. */
export interface Crumb {
  label: ReactNode
  onSelect?: () => void
}

export interface HeaderState {
  crumbs: Crumb[]
  /** Page-level controls shown in the header beside the path. */
  actions: ReactNode
}

const empty: HeaderState = { crumbs: [], actions: null }
let current = empty
const listeners = new Set<() => void>()

function set(state: HeaderState) {
  current = state
  for (const l of listeners) l()
}

function subscribe(l: () => void) {
  listeners.add(l)
  return () => listeners.delete(l)
}

/** Read by the shell. */
export function useHeaderState(): HeaderState {
  return useSyncExternalStore(
    subscribe,
    () => current,
    () => current,
  )
}

/**
 * Called by a page to own the header while it is mounted: the path shown as
 * breadcrumbs and any controls that belong beside it. Cleared on unmount.
 * Pass a memoised `crumbs` array (or a module constant) so the store is only
 * written when the path changes.
 */
export function useHeader(crumbs: Crumb[], actions: ReactNode = null) {
  useEffect(() => {
    set({ crumbs, actions })
  }, [crumbs, actions])
  useEffect(() => () => set(empty), [])
}
