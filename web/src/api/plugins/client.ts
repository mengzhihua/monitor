import { auth } from '../auth'
import { ApiError, get, send } from '../transport'
import type { PlatformInfo, PluginActionRequest, PluginCatalog } from './types'

/** Plugin processes belong to this server; the selected monitoring node never applies. */
export const pluginsApi = {
  setCloudDesktop: (enabled: boolean, allowHTTP?: boolean) =>
    send<{ enabled: boolean; allow_http?: boolean }>('POST', '/api/v1/plugins/cloud-desktop', { enabled, allow_http: allowHTTP }),
  platform: (signal?: AbortSignal) => get<PlatformInfo>('/api/v1/platform', signal),
  catalog: (signal?: AbortSignal) => get<PluginCatalog>('/api/v1/plugins', signal),
  act: (body: PluginActionRequest, signal?: AbortSignal) => send<PluginCatalog>('POST', '/api/v1/plugins/actions', body, signal),
  install: async (file: File, signal?: AbortSignal) => {
    const body = new FormData()
    body.set('package', file)
    const headers = new Headers()
    if (auth.token) headers.set('Authorization', `Bearer ${auth.token}`)
    const response = await fetch('/api/v1/plugins/install', { method: 'POST', headers, body, signal })
    if (!response.ok) throw new ApiError(response.status, await response.text())
    return response.json() as Promise<PluginCatalog>
  },
  uiTicket: (id: string, signal?: AbortSignal) => send<{ ticket: string; entry: string; url: string }>('POST', '/api/v1/plugins/ui-ticket', { id }, signal),
}
