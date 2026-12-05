import { expect, test, type APIRequestContext, type Page } from '@playwright/test'
import type { NodesResponse } from '../src/api/hub/types'
import { openTools } from './mobile-navigation'

const nodesURL = '**/api/v1/nodes'
const sharedFile = '分享 文件.txt'

test.beforeEach(async ({ request, baseURL }) => {
  const result = await request.post('/api/v1/plugins/cloud-desktop', {
    headers: { Authorization: 'Bearer browser-admin-token', Origin: baseURL! },
    data: { enabled: true },
  })
  expect(result.ok()).toBe(true)
})

async function openUnavailableShare(page: Page, request: APIRequestContext, origin: string, folder: string, failure: 'inventory' | 'directory') {
  const headers = { Authorization: 'Bearer browser-admin-token', Origin: origin }
  expect((await request.post('/api/v1/files/mkdir', { headers, data: { path: folder } })).ok()).toBe(true)
  expect((await request.post('/api/v1/files/upload', {
    headers, data: { path: folder + '/' + sharedFile, data: Buffer.from('shared').toString('base64') },
  })).ok()).toBe(true)
  const inventory = await request.get('/api/v1/nodes', { headers })
  expect(inventory.ok()).toBe(true)
  const { nodes }: NodesResponse = await inventory.json()
  const host = nodes.find(node => node.local)!
  const endpoint = failure === 'directory' ? '**/api/v1/files/list?*' : nodesURL
  await page.route(endpoint, route => route.fulfill({ status: 503, body: '临时读取失败' }))
  const params = new URLSearchParams({ view: 'files', fileNode: host.id, file: folder + '/' + sharedFile, token: 'browser-admin-token' })
  await page.goto('/?' + params)
  const pane = page.locator('.pane')
  const retry = pane.getByRole('alert').getByRole('button', { name: '重新读取' })
  await expect(retry).toBeVisible()
  await page.unroute(endpoint)
  return { host, inventory, pane, retry }
}

for (const failure of ['inventory', 'directory'] as const) {
  test('retry selects the shared file after a failed ' + failure + ' request', async ({ page, request, baseURL }, info) => {
    const folder = 'shared-retry-' + failure + '-' + info.project.name
    const { host, pane, retry } = await openUnavailableShare(page, request, baseURL!, folder, failure)
    await retry.click()
    const path = page.getByRole('navigation', { name: '文件路径' })
    await expect(path.getByRole('button', { name: host.hostname, exact: true })).toBeVisible()
    await expect(page.getByRole('textbox', { name: '地址' })).toHaveValue('/' + folder)
    await expect(pane.locator('.item').filter({ hasText: sharedFile })).toHaveAttribute('aria-pressed', 'true')
  })
}

test('opening a different location cancels a pending share retry', async ({ page, request, baseURL }, info) => {
  const folder = 'shared-retry-leave-' + info.project.name
  const { host, inventory, pane, retry } = await openUnavailableShare(page, request, baseURL!, folder, 'inventory')
  let release!: () => void
  const hold = new Promise<void>(resolve => { release = resolve })
  let held = false
  const reads: string[] = []
  page.on('request', req => {
    if (new URL(req.url()).pathname === '/api/v1/files/list') reads.push(req.postDataJSON().path)
  })
  await page.route(nodesURL, async route => {
    if (held) return route.continue()
    held = true
    await hold
    await route.fulfill({ response: inventory })
  })
  try {
    await retry.click()
    await expect.poll(() => held).toBe(true)
    await page.getByRole('navigation', { name: '文件路径' }).getByRole('button', { name: '我的电脑' }).click()
    await pane.locator('.item.host').filter({ hasText: host.hostname }).click()
    await expect(pane.locator('.item').filter({ hasText: folder })).toBeVisible()
  } finally {
    release()
    await page.unrouteAll({ behavior: 'wait' })
  }
  await expect(page.getByRole('textbox', { name: '地址' })).toHaveValue('/')
  await expect(pane.getByRole('heading', { name: host.hostname, exact: true })).toBeVisible()
  expect(reads).toContain('.')
  expect(reads).not.toContain(folder)
})

test('retry opens the registered remote host and selects a restored file on its page', async ({ page, request }) => {
  const inventory = await request.get('/api/v1/nodes', { headers: { Authorization: 'Bearer browser-admin-token' } })
  expect(inventory.ok()).toBe(true)
  const { nodes, now }: NodesResponse = await inventory.json()
  const local = nodes.find(node => node.local)!
  const remote = { ...local, id: 'remote-share-host', hostname: '远端文件主机', local: false, status: 'offline' }
  await page.route(nodesURL, route => route.fulfill({ json: { nodes: [local, remote], now } }))

  const folder = '共享目录'
  const target = 'item-101.txt'
  const entries = Array.from({ length: 101 }, (_, i) => ({
    name: 'item-' + (i + 1) + '.txt', kind: 'file', size: 1, modified: 0,
  }))
  let fileRestored = false
  const reads: { node: string | null; path: string }[] = []
  await page.route('**/api/v1/files/list?*', route => {
    const req = route.request()
    reads.push({ node: new URL(req.url()).searchParams.get('node'), path: req.postDataJSON().path })
    return route.fulfill({ json: fileRestored ? entries : entries.slice(0, 100) })
  })
  const params = new URLSearchParams({ view: 'files', fileNode: remote.id, file: folder + '/' + target, token: 'browser-admin-token' })
  await page.goto('/?' + params)
  const alert = page.locator('.pane').getByRole('alert')
  const retry = alert.getByRole('button', { name: '重新读取' })
  await expect(alert).toContainText('分享的主机离线')
  expect(reads).toEqual([])

  remote.status = 'live'
  await retry.click()
  await expect(alert).toContainText('分享的项目已移动或删除')
  const remoteRead = { node: remote.id, path: folder }
  expect(reads).toEqual([remoteRead])

  fileRestored = true
  await retry.click()
  await expect(page.locator('.pane .item').filter({ hasText: target })).toHaveAttribute('aria-pressed', 'true')
  await expect(page.locator('.browser footer')).toContainText('2 / 2')
  expect(reads).toEqual([remoteRead, remoteRead])
})

test('leaving a shared folder clears its target on new entries and Back restores the original link', async ({ page, request, baseURL }, info) => {
  const headers = { Authorization: 'Bearer browser-admin-token', Origin: baseURL! }
  const folder = 'shared-history-' + info.project.name
  expect((await request.post('/api/v1/files/mkdir?node=', { headers, data: { path: folder } })).ok()).toBe(true)

  await page.goto('/?view=files&token=browser-admin-token&node=local&fileNode=local&file=/' + folder + '/')
  const sharedFolder = page.getByRole('heading', { name: folder, exact: true })
  await expect(sharedFolder).toBeVisible()
  const originalURL = page.url()
  const cleanWorkspace = (view: string) => (url: URL) =>
    url.searchParams.get('view') === view && url.searchParams.get('node') === 'local'
    && !url.searchParams.has('file') && !url.searchParams.has('fileNode')

  await page.getByRole('button', { name: '返回监控' }).filter({ visible: true }).click()
  await expect(page).toHaveURL(cleanWorkspace('operations'))
  await openTools(page)
  await page.getByTitle('主机文件管理').click()
  await expect(page).toHaveURL(cleanWorkspace('files'))
  await expect(page.getByRole('region', { name: '桌面快捷方式' })).toBeVisible()
  await expect(sharedFolder).toBeHidden()

  await page.goBack()
  await expect(page).toHaveURL(cleanWorkspace('operations'))
  await page.goBack()
  await expect(page).toHaveURL(originalURL)
  await expect(sharedFolder).toBeVisible()
})
