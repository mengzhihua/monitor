import { ApiError } from '../../api/transport'

export function disconnected(reason: unknown) {
  return reason instanceof ApiError && (reason.detail === 'node is offline' || reason.detail === 'agent disconnected')
}
export function downloadInterruption(reason: unknown) {
  if (!(reason instanceof ApiError)) return
  if (!reason.status) return '未收到完整响应，请检查连接后继续下载。'
  if (reason.status === 400 && (disconnected(reason) || reason.detail === 'context deadline exceeded' ||
    reason.detail === '文件操作进行中，请重试')) return fileMessage(reason)
  if (reason.status === 408 || reason.status === 429 || reason.status >= 500) return fileMessage(reason)
}
export function fileMessage(reason: unknown) {
  if (disconnected(reason)) return '操作时主机离线，请在连接恢复后重试。'
  if (reason instanceof ApiError && reason.status) {
    if (reason.detail === 'context deadline exceeded') return '等待主机响应超时，请检查主机连接。'
    return `${reason.detail || '文件操作失败'}（HTTP ${reason.status}）`
  }
  return reason instanceof Error ? reason.message : '文件操作失败'
}
