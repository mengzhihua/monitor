import type { Component } from 'vue'

/** Public instance boundary between the workspace host and a feature module. */
export interface WorkspaceModuleHandle {
  /** Return false while saving or when the user declines to discard a draft. */
  canLeave?: () => boolean
  /** Optional chart drill-down; the host queues it while a lazy module loads. */
  showChart?: (id: string) => void
}

/** Only modules already available to the signed-in user reach the desktop. */
export interface DesktopEntry {
  id: string
  label: string
  description: string
  group: string
  icon?: string
  shortcut?: 'builtin' | 'monitor'
  open?: () => void
}

export interface DesktopApplication extends DesktopEntry {
  component: Component
  bindings?: Record<string, unknown>
}

export interface DesktopCatalog {
  hostname: string
  host: Component
  apps: DesktopApplication[]
  monitor: DesktopEntry[]
}

/** Use a captured file target. Only backup operations may target a remote Agent. */
export interface DesktopFolder {
  path: string
  remote?: { id: string; hostname: string }
}

export interface DesktopFiles {
  available: boolean
  folder?: DesktopFolder
  open: (path: string, file?: boolean) => void
}
