import { ApiError } from '../../api/transport'

export function disconnected(reason: unknown) {
  return reason instanceof ApiError && (reason.detail === 'node is offline' || reason.detail === 'agent disconnected')
}
export function fileMessage(reason: unknown) {
  if (disconnected(reason)) return '操作时主机离线，请在连接恢复后重试。'
  if (reason instanceof ApiError && reason.status) {
    if (reason.detail === 'context deadline exceeded') return '等待主机响应超时，请检查主机连接。'
    return `${reason.detail || '文件操作失败'}（HTTP ${reason.status}）`
  }
  return reason instanceof Error ? reason.message : '文件操作失败'
}
