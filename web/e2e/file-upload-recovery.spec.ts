import { readFile } from 'node:fs/promises'
import { expect, test, type Page } from '@playwright/test'
import { holdReply } from './file-reply'
import type { NodesResponse } from '../src/api/hub/types'

const token = 'browser-admin-token'
const file = (name: string) => ({ name, mimeType: 'text/plain', buffer: Buffer.from('local-' + name) })

async function switchAccount(page: Page) {
  await page.evaluate(() => {
    const frame = document.createElement('iframe')
    frame.hidden = true
    document.body.appendChild(frame)
    frame.contentWindow!.sessionStorage.setItem('monitor.token', 'browser-admin-b-token')
  })
}

test.beforeEach(async ({ request, baseURL }) => {
  for (const account of [token, 'browser-admin-b-token']) {
    const response = await request.post('/api/v1/plugins/cloud-desktop', {
      headers: { Authorization: 'Bearer ' + account, Origin: baseURL! }, data: { enabled: true },
    })
    expect(response.ok()).toBe(true)
  }
})

test('retry uploads only the unfinished files and can skip an existing name', async ({ page, request, baseURL }, info) => {
  const folder = 'retry-batch-' + info.project.name
  const headers = { Authorization: 'Bearer ' + token, Origin: baseURL! }
  const existing = folder + '/existing.txt'
  expect((await request.post('/api/v1/files/mkdir', { headers, data: { path: folder } })).ok()).toBe(true)
  expect((await request.post('/api/v1/files/upload', {
    headers, data: { path: existing, data: Buffer.from('original').toString('base64') },
  })).ok()).toBe(true)
  await page.goto('/?' + new URLSearchParams({ view: 'files', fileNode: 'local', file: folder + '/', token }))
  const panel = page.getByRole('region', { name: '上传队列' })
  const button = (name: string) => page.getByRole('button', { name, exact: true })
  const writes: string[] = []
  let failList = false
  await page.route('**/api/v1/files/upload?*', route => {
    writes.push(route.request().postDataJSON().path)
    if (writes.length === 2) {
      failList = true
      return route.fulfill({ status: 503, body: '临时中断' })
    }
    return route.continue()
  })
  await page.route('**/api/v1/files/list?*', route => {
    if (!failList) return route.continue()
    failList = false
    return route.fulfill({ status: 503, body: '目录暂时不可用' })
  })
  await expect(button('上传')).toBeEnabled()
  const names = ['first.txt', 'retry.txt', 'existing.txt', 'last.txt']
  await page.locator('input[type=file]').setInputFiles(names.map(file))
  await expect(panel).toContainText('已上传 1/4')
  await expect(panel).toContainText('retry.txt')
  await expect(panel).toContainText('临时中断')
  await expect(page.locator('.pane').getByRole('alert')).toContainText('目录暂时不可用')
  await button('重新读取').click()
  await expect(page.locator('.pane .item')).toHaveCount(2)
  await expect(panel).toContainText('retry.txt')
  expect(writes).toEqual([folder + '/first.txt', folder + '/retry.txt'])

  await button('重试上传').click()
  await expect(panel).toContainText('已上传 2/4')
  await expect(panel).toContainText('existing.txt')
  await expect(button('跳过并继续')).toBeInViewport()
  await button('跳过并继续').click()
  await expect(panel).toHaveCount(0)
  await expect(page.locator('.browser footer')).toContainText('已上传 3/4，已跳过 1')
  expect(writes).toEqual(['first.txt', 'retry.txt', 'retry.txt', 'existing.txt', 'last.txt'].map(n => folder + '/' + n))
  for (const name of names) {
    const read = await request.post('/api/v1/files/read', { headers, data: { path: folder + '/' + name } })
    expect(read.ok()).toBe(true)
    expect(Buffer.from(await read.json(), 'base64').toString()).toBe(name === 'existing.txt' ? 'original' : 'local-' + name)
  }
})

test('stopping during a committed write resumes at the next file and leaves no queue on navigation', async ({ page }, info) => {
  await page.goto('/?view=files&fileNode=local&file=/&token=' + token)
  const input = page.locator('input[type=file]')
  const panel = page.getByRole('region', { name: '上传队列' })
  const button = (name: string) => page.getByRole('button', { name, exact: true })
  await expect(input).toBeEnabled()
  const names = ['one', 'two', 'three'].map(n => 'paused-' + info.project.name + '-' + n + '.txt')
  let release!: () => void
  const gate = new Promise<void>(resolve => { release = resolve })
  const writes: string[] = []
  let saved = false
  await page.route('**/api/v1/files/upload?*', async route => {
    writes.push(route.request().postDataJSON().path)
    if (writes.length === 3) return route.fulfill({ status: 503, body: '中断' })
    const response = await route.fetch()
    expect(response.ok()).toBe(true)
    saved = true
    await gate
    await route.fulfill({ response })
  })
  try {
    await input.setInputFiles(names.map(file))
    await expect.poll(() => saved).toBe(true)
    await expect(button('刷新')).toBeDisabled()
    await button('停止上传').click()
  } finally { release() }
  await expect(panel).toContainText('已上传 1/3')
  await expect(panel).toContainText(names[1]!)
  await button('继续上传').click()
  await expect(panel).toContainText('已上传 2/3')
  expect(writes).toEqual(names)
  await button('上级').click()
  await expect(panel).toHaveCount(0)
  await button('后退').click()
  await expect(input).toBeEnabled()
  await expect(panel).toHaveCount(0)
  expect(writes).toEqual(names)
})

test('switching accounts drops an unfinished upload queue', async ({ page }) => {
  await page.goto('/?view=files&fileNode=local&file=/&token=' + token)
  const input = page.locator('input[type=file]')
  const panel = page.getByRole('region', { name: '上传队列' })
  await expect(input).toBeEnabled()
  await page.route('**/api/v1/files/upload?*', route => route.fulfill({ status: 503, body: '稍后重试' }))
  await input.setInputFiles([file('private.txt'), file('later.txt')])
  await expect(panel).toContainText('private.txt')
  await switchAccount(page)
  await expect(panel).toHaveCount(0)
  await expect(page.locator('.pane .item.host').first()).toBeVisible()
  await expect(page.getByRole('button', { name: '后退' })).toBeDisabled()
})

test('a conflicting large file can be saved under a new name and located after a failed reload', async ({ page, request, baseURL }, info) => {
  const original = 'report-' + info.project.name + '.bin'
  const renamed = 'revised-' + info.project.name + '.bin'
  const bytes = Buffer.alloc(700000, 91)
  const headers = { Authorization: 'Bearer ' + token, Origin: baseURL! }
  expect((await request.post('/api/v1/files/upload', {
    headers, data: { path: original, data: Buffer.from('keep').toString('base64') },
  })).ok()).toBe(true)
  await page.goto('/?view=files&fileNode=local&file=/&token=' + token)
  const input = page.locator('input[type=file]')
  const button = (name: string) => page.getByRole('button', { name, exact: true })
  const panel = page.getByRole('region', { name: '上传队列' })
  await expect(input).toBeEnabled()
  const starts: string[] = []
  page.on('request', req => {
    if (new URL(req.url()).pathname === '/api/v1/files/upload-start') starts.push(req.postDataJSON().path)
  })
  await input.setInputFiles({ name: original, buffer: bytes, mimeType: 'application/octet-stream' })
  await expect(panel).toContainText('已有同名项目')
  await button('换名上传').click()
  const name = page.getByRole('textbox', { name: '名称' })
  await expect(name).toHaveValue(original)
  await button('确定').click()
  await expect(page.locator('.prompt').getByRole('alert')).toContainText('已有同名项目')
  await button('取消').click()
  await expect(panel).toContainText(original)
  await button('换名上传').click()
  await name.fill(renamed)
  await page.route('**/api/v1/files/list?*', route => route.fulfill({ status: 503, body: '稍后读取' }), { times: 1 })
  await name.press('Enter')
  await expect(page.locator('.pane').getByRole('alert')).toContainText('已保存「' + renamed + '」')
  await button('重新读取').click()
  await expect(page.locator('.pane .item.chosen')).toContainText(renamed)
  await expect(panel).toHaveCount(0)
  expect(starts).toEqual([original, renamed])
  const download = page.waitForEvent('download')
  await button('下载').click()
  const saved = await download
  expect(saved.suggestedFilename()).toBe(renamed)
  expect((await readFile(await saved.path())).equals(bytes)).toBe(true)
  const read = await request.post('/api/v1/files/read', { headers, data: { path: original } })
  expect(await read.json()).toBe(Buffer.from('keep').toString('base64'))
})

test('an account switch releases an in-flight chunked upload before another account uploads', async ({ page, request, baseURL }, info) => {
  await page.goto('/?view=files&fileNode=local&file=/&token=' + token)
  const input = page.locator('input[type=file]')
  const batch = ['old-', 'later-', 'new-'].map(prefix => ({
    name: prefix + info.project.name + '-' + info.repeatEachIndex + '.bin', buffer: Buffer.alloc(700000, 77), mimeType: 'application/octet-stream',
  }))
  await expect(input).toBeEnabled()
  // Hold the acknowledgement after Chromium receives it. Removing a one-shot
  // network route during cleanup can leave the following cancel request pending.
  const release = await holdReply(page, '/api/v1/files/upload-start')
  const started: string[] = []
  page.on('request', req => {
    if (new URL(req.url()).pathname === '/api/v1/files/upload-start') started.push(req.postDataJSON().path)
  })
  const [staged] = await Promise.all([
    page.waitForResponse(r => new URL(r.url()).pathname === '/api/v1/files/upload-start'),
    input.setInputFiles(batch.slice(0, 2)),
  ])
  expect(staged.ok()).toBe(true)
  let cleaned = false
  try {
    await switchAccount(page)
    await page.locator('.pane .item.host').filter({ hasText: 'browser-test' }).click()
    await expect(input).toBeEnabled()
    await input.setInputFiles(batch[2]!)
    const waiting = page.getByRole('progressbar', { name: /等待上次上传结束/ })
    await expect(waiting).toBeVisible()
    await expect(waiting).not.toHaveAttribute('aria-valuenow')
    await expect(page.locator('.transfer-progress')).not.toContainText(batch[0]!.name)
    await page.getByRole('button', { name: '停止上传' }).click()
    const resume = page.getByRole('button', { name: '继续上传' })
    await expect(resume).toBeEnabled()
    await resume.click()
    await expect(waiting).toBeVisible()
    expect(started).toEqual([batch[0]!.name])
    const cleanup = page.waitForResponse(r => new URL(r.url()).pathname === '/api/v1/files/upload-cancel')
    release()
    const response = await cleanup
    // Chromium may not read the response body until the app resumes.
    expect(response.request().postDataJSON().id).toBe((await staged.json()).id)
    expect(response.ok()).toBe(true)
    cleaned = true
  } finally {
    release()
    // A failed assertion must not leave this test's slot for the next case.
    if (!cleaned) {
      const { id, receipt } = await staged.json()
      await request.post('/api/v1/files/upload-cancel', {
        headers: { Authorization: 'Bearer ' + token, Origin: baseURL! }, data: { path: batch[0]!.name, id, receipt },
      })
    }
  }
  await expect(page.locator('.pane .item.chosen')).toContainText(batch[2]!.name)
  await expect(page.getByRole('region', { name: '上传队列' })).toHaveCount(0)
  expect(started).toEqual([batch[0]!.name, batch[2]!.name])
  await expect(page.locator('.pane .item').filter({ hasText: batch[0]!.name })).toHaveCount(0)
})

test('an offline host updates the taskbar and shows one recovery message without the request URL', async ({ page, request }) => {
  const inventory = await request.get('/api/v1/nodes', { headers: { Authorization: 'Bearer ' + token } })
  expect(inventory.ok()).toBe(true)
  const { nodes, now }: NodesResponse = await inventory.json()
  const local = nodes.find(node => node.local)!
  const remote = { ...local, local: false, id: 'remote-upload-host', hostname: '文件主机', status: 'live' }
  await page.route('**/api/v1/nodes', route => route.fulfill({ json: { now, nodes: [local, remote] } }))
  const item = { name: 'retry.txt', kind: 'file', size: 15, modified: 0 }
  const offline = { status: 400, body: 'node is offline\n' }
  let writes = 0
  await page.route('**/api/v1/files/list?node=' + remote.id, route => remote.status === 'offline'
    ? route.fulfill(offline)
    : route.fulfill({ json: writes ? [item] : [] }))
  await page.route('**/api/v1/files/upload?node=' + remote.id, route => {
    writes++
    return remote.status === 'offline' ? route.fulfill(offline) : route.fulfill({ status: 204 })
  })
  await page.goto('/?' + new URLSearchParams({ view: 'files', fileNode: remote.id, file: '/', token }))
  const input = page.locator('input[type=file]')
  const taskbar = page.getByRole('button', { name: '查看主机连接状态' })
  await expect(input).toBeEnabled()
  await expect(taskbar).toContainText('2 / 2 在线')
  remote.status = 'offline'
  await input.setInputFiles(file(item.name))
  const explorer = page.locator('.browser')
  await expect(explorer.getByText(/主机离线/)).toHaveCount(1)
  await expect(explorer).not.toContainText('/api/v1/')
  await expect(explorer).not.toContainText(remote.id)
  await expect(taskbar).toContainText('1 / 2 在线')
  await expect(explorer.getByRole('button', { name: '诊断此目录' })).toBeEnabled()
  remote.status = 'live'
  await explorer.getByRole('button', { name: '重试上传' }).click()
  await expect(taskbar).toContainText('2 / 2 在线')
  await expect(explorer.locator('.item.chosen')).toContainText(item.name)
  await expect(explorer.getByRole('alert')).toHaveCount(0)
  expect(writes).toBe(2)
})

test('a lost finish response can be checked byte for byte before continuing without duplicate writes', async ({ page }, info) => {
  await page.goto('/?view=files&fileNode=local&file=/&token=' + token)
  const input = page.locator('input[type=file]')
  const panel = page.getByRole('region', { name: '上传队列' })
  const button = (name: string) => page.getByRole('button', { name, exact: true })
  await expect(input).toBeEnabled()
  const suffix = info.project.name + '-' + info.repeatEachIndex
  const name = 'unconfirmed-' + suffix + '.bin'
  const next = file('after-check-' + suffix + '.txt')
  const bytes = Buffer.alloc(700000, 93)
  const original = { name, mimeType: 'application/octet-stream', buffer: bytes }
  const writes: string[] = []
  const reads: string[] = []
  const downloads: string[] = []
  page.on('download', download => downloads.push(download.suggestedFilename()))
  page.on('request', req => {
    const path = new URL(req.url()).pathname
    if (path.endsWith('/upload-start') || path.endsWith('/upload')) writes.push(req.postDataJSON().path)
    if (path.endsWith('/read-chunk')) reads.push(req.postDataJSON().offset)
  })
  await page.route('**/api/v1/files/upload-finish?*', async route => {
    expect((await route.fetch()).ok()).toBe(true)
    await route.abort('failed')
  })
  // The backend has committed the file. Start checking recovery only once
  // the browser has actually observed the missing acknowledgement.
  const [failed] = await Promise.all([
    page.waitForEvent('requestfailed', req => new URL(req.url()).pathname === '/api/v1/files/upload-finish'),
    input.setInputFiles([original, next]),
  ])
  expect(failed.postDataJSON().path).toBe(name)
  await expect(panel).toContainText('已有同名项目')
  await expect(button('重试上传')).toHaveCount(0)
  await expect(button('核对内容')).toBeInViewport()
  expect(reads).toEqual([])
  await button('核对内容').click()
  await expect(panel).toContainText('内容一致')
  await expect(panel).not.toContainText('上传中断')
  await expect(panel).toContainText('剩余 1 个文件')
  expect(reads).toEqual(['0', '524288'])
  expect(writes).toEqual([name])
  await button('跳过并继续').click()
  await expect(page.locator('.pane .item').filter({ hasText: next.name })).toBeVisible()
  await expect(panel).toHaveCount(0)
  expect(writes).toEqual([name, next.name])

  // Only the last byte differs. Length and first-chunk comparisons aren't sufficient.
  const changed = Buffer.from(bytes)
  changed[changed.length - 1] = 1
  await input.setInputFiles({ ...original, buffer: changed })
  await expect(panel).toContainText('已有同名项目')
  let release!: () => void
  const gate = new Promise<void>(resolve => { release = resolve })
  let held = false
  await page.route('**/api/v1/files/read-chunk?*', async route => {
    held = true
    await gate
    await route.continue()
  }, { times: 1 })
  try {
    await button('核对内容').click()
    await expect.poll(() => held).toBe(true)
    await button('停止核对').click()
    await expect(page.locator('.browser footer')).toContainText('已停止核对')
    await expect(panel).not.toContainText('内容一致')
  } finally { release() }
  await button('核对内容').click()
  await expect(panel).toContainText('内容不同')
  await expect(button('换名上传')).toBeEnabled()
  expect(reads).toEqual(['0', '524288', '0', '0', '524288'])
  expect(writes).toEqual([name, next.name, name])
  expect(downloads).toEqual([])
  await button('清空队列').click()
  await expect(panel).toHaveCount(0)
})
