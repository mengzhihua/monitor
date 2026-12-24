import { get, send } from '../transport'

export interface BackupItem { id: string; name: string; path: string; created: number; size: number }
export interface SchedulerJob {
  id: string; name: string; interval: number; enabled: boolean
  action: { kind: 'function' | 'command'; name: string; args?: Record<string, string> }
  last_run?: number; last_error?: string
}
export interface SchedulerSnapshot { jobs: SchedulerJob[]; functions: string[]; commands: string[] }
export interface ContainerInfo { id: string; name: string; image: string; state: string; status: string }
export interface ContainerSnapshot { available: boolean; reason?: string; containers: ContainerInfo[] }

export const applianceApi = {
  backup: (action: string, args: Record<string, string>, signal?: AbortSignal) =>
    send<unknown>('POST', `/api/v1/files/${action}`, args, signal),
  jobs: (signal?: AbortSignal) => get<SchedulerSnapshot>('/api/v1/scheduler/jobs', signal),
  saveJob: (job: Partial<SchedulerJob>, signal?: AbortSignal) => send<SchedulerJob>('POST', '/api/v1/scheduler/jobs', job, signal),
  deleteJob: (id: string, signal?: AbortSignal) => send<{ ok: boolean }>('DELETE', `/api/v1/scheduler/jobs/${id}`, undefined, signal),
  runJob: (id: string, signal?: AbortSignal) => send<SchedulerJob>('POST', `/api/v1/scheduler/jobs/${id}/run`, {}, signal),
  containers: (signal?: AbortSignal) => get<ContainerSnapshot>('/api/v1/containers', signal),
  containerAction: (id: string, action: 'start' | 'stop' | 'restart', signal?: AbortSignal) =>
    send<{ ok: boolean }>('POST', `/api/v1/containers/${id}/${action}`, {}, signal),
}
