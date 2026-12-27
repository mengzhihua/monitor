import { randomBytes } from 'node:crypto'
import { readFile } from 'node:fs/promises'
import { expect, test as base, type Download, type Page } from '@playwright/test'
import { unzipSync } from 'fflate'
import type { NodesResponse } from '../src/api/hub/types'

const token = 'browser-admin-token'
const block = 512 * 1024
const pattern = '**/api/v1/files/read-chunk?*'
const tool = (page: Page, name: string) => page.locator('.toolbar').getByRole('button', { name, exact: true })
const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true })
const task = (page: Page) => page.getByRole('region', { name: '下载任务' })
const readLogs = (page: Page) => {
  const saved: string[] = []
  const calls: { node: string | null; path: string; offset: number; revision: string }[] = []
  const writes: string[] = []
  page.on('download', item => saved.push(item.suggestedFilename()))
  page.on('request', req => {
    const url = new URL(req.url())
    if (!url.pathname.startsWith('/api/v1/files/')) return
    const action = url.pathname.split('/').at(-1)
    if (action === 'read-chunk') {
      const { path, offset, revision } = req.postDataJSON()
      calls.push({ node: url.searchParams.get('node'), path, offset: Number(offset), revision })
    } else if (action && !['list', 'read', 'usage', 'stat', 'search', 'trash-list'].includes(action)) writes.push(action)
  })
  return { calls, saved, writes }
}

const test = base.extend<{ source: string }>({
  source: async ({ page, request, baseURL }, use, info) => {
    const headers = { Authorization: 'Bearer ' + token, Origin: baseURL! }
    const enabled = await request.post('/api/v1/plugins/cloud-desktop', { headers, data: { enabled: true } })
    expect(enabled.ok()).toBe(true)
    const path = '来源-' + info.project.name + '-' + info.testId.slice(-9) + '-' + info.repeatEachIndex
    for (const name of [path, path + '/其他']) {
      const response = await request.post('/api/v1/files/mkdir', { headers, data: { path: name } })
      expect(response.ok()).toBe(true)
    }
    const [listing] = await Promise.all([
      page.waitForResponse(res => new URL(res.url()).pathname === '/api/v1/files/list' && res.request().postDataJSON().path === path),
      page.goto('/?view=files&fileNode=local&file=' + encodeURIComponent(path + '/') + '&token=' + token),
    ])
    expect(listing.ok()).toBe(true)
    await expect(page.locator('.pane h2')).toHaveText(path)
    await expect(page.locator('.pane .item')).toHaveCount(1)
    await use(path)
  },
})

async function selectFiles(page: Page, items: Record<string, Buffer>) {
  const list = Object.entries(items)
  await page.locator('.explorer input[type=file]').setInputFiles(list.map(([name, buffer]) => ({
    name, mimeType: 'application/octet-stream', buffer,
  })))
  await expect(page.locator('.pane .item')).toHaveCount(list.length + 1)
  await tool(page, '列表视图').click()
  if (list.length > 1) {
    for (const [name] of list) await page.getByRole('checkbox', { name: '选择 ' + name, exact: true }).click()
  }
  await expect(page.locator('.pane .item.chosen')).toHaveCount(list.length)
}
async function checkZip(download: Download, items: Record<string, Buffer>) {
  expect(download.suggestedFilename()).toMatch(/\.zip$/i)
  const archive = unzipSync(await readFile((await download.path())!))
  expect(Object.keys(archive).sort()).toEqual(Object.keys(items).sort())
  for (const [name, data] of Object.entries(items)) expect(data.equals(archive[name]!)).toBe(true)
}
function interrupt(page: Page, name: string, offset: number) {
  let pending = true
  return page.route(pattern, route => {
    const part = route.request().postDataJSON()
    if (!pending || !part.path.endsWith('/' + name) || Number(part.offset) !== offset) return route.fallback()
    pending = false
    return route.fulfill({ status: 400, body: 'agent disconnected' })
  })
}

// Hold a real answer after the host has released its file-operation lock.
async function holdBlock(page: Page, offset: number) {
  let held = false
  let release!: () => void
  const gate = new Promise<void>(resolve => { release = resolve })
  await page.route(pattern, async route => {
    if (held || Number(route.request().postDataJSON().offset) !== offset) return route.continue()
    const response = await route.fetch()
    expect(response.ok()).toBe(true)
    held = true
    await gate
    await route.fulfill({ response })
  })
  return { release, wait: () => expect.poll(() => held).toBe(true) }
}

test('multiple selected files download as one ZIP without writing an archive on the host', async ({ page, source }) => {
  const items = { 'a 中文.txt': Buffer.from('中文内容，你好！'), 'b 空文件.txt': Buffer.alloc(0), 'c.bin': randomBytes(block + 37) }
  await selectFiles(page, items)
  const { calls, saved, writes } = readLogs(page)
  await expect(tool(page, '打包下载')).toBeEnabled()
  const done = page.waitForEvent('download')
  await tool(page, '打包下载').click()
  await checkZip(await done, items)
  expect(saved).toHaveLength(1)
  expect(writes).toEqual([])
  expect(calls.map(c => c.path)).toEqual(['a 中文.txt', 'b 空文件.txt', 'c.bin', 'c.bin'].map(n => source + '/' + n))
  expect(calls.every(c => c.node === '')).toBe(true)
  await expect(page.locator('.pane .item.chosen')).toHaveCount(3)
  await expect(page.locator('.browser footer')).toContainText('3 个文件已打包，已交给浏览器下载')
})

test('a ZIP resumes its unfinished member from another directory without reading completed files again', async ({ page, source }, info) => {
  if (info.project.name === 'mobile') await page.setViewportSize({ width: 320, height: 568 })
  const items = { 'a.txt': Buffer.from('first'), 'b.bin': randomBytes(block + 37), 'c.txt': Buffer.from('last') }
  await selectFiles(page, items)
  await interrupt(page, 'b.bin', block)
  const { calls, saved, writes } = readLogs(page)
  await expect(tool(page, '打包下载')).toBeVisible()
  await tool(page, '打包下载').click()
  await expect(task(page)).toContainText('下载中断')
  await expect(task(page)).toContainText('2/3')
  await page.locator('.pane .item').filter({ hasText: '其他' }).dblclick()
  await expect(page.locator('.pane h2')).toHaveText('其他')
  await expect(task(page)).toContainText(source)
  await expect(button(page, '继续下载')).toBeInViewport()
  await expect(button(page, '返回来源')).toBeInViewport()
  expect(saved).toEqual([])
  const done = page.waitForEvent('download')
  await button(page, '继续下载').click()
  await checkZip(await done, items)
  expect(calls.map(c => c.offset)).toEqual([0, 0, block, block, 0])
  expect(calls[2]!.revision).toBeTruthy()
  expect(calls[3]).toEqual(calls[2])
  expect(calls[4]!.revision).toBe('')
  expect(calls.every(c => c.path.startsWith(source + '/') && !c.path.includes('其他'))).toBe(true)
  expect(writes).toEqual([])
  expect(saved).toHaveLength(1)
  await expect(page.locator('.pane h2')).toHaveText('其他')
  await expect(task(page)).toHaveCount(0)
})

test('a running read stays bound to the original path while navigating and refreshing', async ({ page, source }) => {
  const content = randomBytes(block * 2 + 37)
  await selectFiles(page, { 'file.bin': content })
  const { calls, saved } = readLogs(page)
  const { release, wait } = await holdBlock(page, block)
  try {
    await tool(page, '下载').click()
    await wait()
    await page.locator('.pane .item').filter({ hasText: '其他' }).dblclick()
    await expect(page.locator('.pane h2')).toHaveText('其他')
    await expect(button(page, '暂停下载')).toBeVisible()
    await button(page, '刷新').click()
    await expect(page.locator('.pane')).toContainText('此文件夹为空')
    expect(saved).toEqual([])
    const done = page.waitForEvent('download')
    release()
    expect(content.equals(await readFile((await (await done).path())!))).toBe(true)
    expect(calls.map(c => c.offset)).toEqual([0, block, block * 2])
    expect(calls.every(c => c.path === source + '/file.bin')).toBe(true)
    await expect(page.locator('.pane h2')).toHaveText('其他')
  } finally { release() }
})

test('grid checkboxes and the context menu download the same visible selection including empty files', async ({ page, source, hasTouch }, info) => {
  if (hasTouch) await page.setViewportSize({ width: 320, height: 568 })
  const items = { '1 资料.txt': Buffer.from('first'), '2 空白.txt': Buffer.alloc(0) }
  const all = { ...items, '3 其他.bin': Buffer.from('not selected') }
  await page.locator('.explorer input[type=file]').setInputFiles(Object.entries(all).map(([name, buffer]) => ({
    name, buffer, mimeType: 'application/octet-stream',
  })))
  await expect(page.locator('.items.grid .item')).toHaveCount(4)
  const { calls, writes } = readLogs(page)
  for (const name of Object.keys(items)) {
    const checkbox = page.getByRole('checkbox', { name: '选择 ' + name, exact: true })
    if (hasTouch) await checkbox.tap()
    else await checkbox.click()
    await expect(checkbox).toHaveAttribute('aria-checked', 'true')
  }
  await expect(tool(page, '打包下载')).toBeInViewport({ ratio: 1 })
  await page.screenshot({ path: info.outputPath('selection.png') })
  const done = page.waitForEvent('download')
  if (hasTouch) await tool(page, '打包下载').tap()
  else {
    await page.locator('.grid .item').filter({ hasText: '1 资料.txt' }).click({ button: 'right' })
    await page.locator('.menu').getByRole('button', { name: '打包下载' }).click()
  }
  await checkZip(await done, items)
  expect(calls.map(c => c.path)).toEqual(Object.keys(items).map(name => source + '/' + name))
  expect(writes).toEqual([])
  const third = page.locator('.grid .item').filter({ hasText: '3 其他.bin' })
  await third.press('Space')
  await expect(page.locator('.grid .item.chosen')).toHaveCount(3)
  await third.press('Space')
  await expect(page.locator('.grid .item.chosen')).toHaveCount(2)
})

test('a mixed selection archives folders on the host and downloads the ZIP', async ({ page, source }) => {
  await selectFiles(page, { 'x.txt': Buffer.from(source) })
  await tool(page, '全选').click()
  const { writes, saved } = readLogs(page)
  const done = page.waitForEvent('download')
  await tool(page, '打包下载').click()
  const archive = unzipSync(await readFile((await (await done).path())!))
  expect(Object.keys(archive).some(name => name === 'x.txt' || name.endsWith('/x.txt'))).toBe(true)
  expect(writes).toContain('zip')
  expect(saved).toHaveLength(1)
})

test('the source directory and diagnostics remain tied to the paused download even from My Computer', async ({ page, source }) => {
  const items = { 'a.bin': randomBytes(block + 1), 'b.txt': Buffer.from('end') }
  await selectFiles(page, items)
  await interrupt(page, 'a.bin', block)
  await tool(page, '打包下载').click()
  await expect(task(page)).toContainText('下载中断')
  await page.getByRole('navigation', { name: '文件路径' }).getByRole('button', { name: '我的电脑' }).click()
  await expect(page.locator('.pane h2')).toHaveText('我的电脑')
  await expect(task(page)).toContainText('browser-test / ' + source)
  await button(page, '诊断来源目录').click()
  const diagnostics = page.getByRole('region', { name: '文件诊断' })
  await expect(diagnostics.getByLabel('目标主机').locator('option:checked')).toHaveText('browser-test')
  await expect(diagnostics.getByLabel('相对路径')).toHaveValue(source)
  await page.locator('.taskbar').getByRole('button', { name: '文件管理' }).click()
  await button(page, '返回来源').click()
  await expect(page.locator('.pane h2')).toHaveText(source)
  await expect(button(page, '返回来源')).toHaveCount(0)
  const done = page.waitForEvent('download')
  await button(page, '继续下载').click()
  await checkZip(await done, items)
})

test('a same-named file elsewhere requires an explicit replacement and never inherits a revision', async ({ page, source }) => {
  const original = randomBytes(block + 20)
  const replacement = randomBytes(block + 20)
  await selectFiles(page, { 'same.bin': original })
  await interrupt(page, 'same.bin', block)
  const { calls, saved } = readLogs(page)
  await tool(page, '下载').click()
  await expect(task(page)).toContainText('下载中断')
  await page.locator('.pane .item').filter({ hasText: '其他' }).dblclick()
  await expect(page.locator('.pane')).toContainText('此文件夹为空')
  await page.locator('.explorer input[type=file]').setInputFiles({
    name: 'same.bin', buffer: replacement, mimeType: 'application/octet-stream',
  })
  await expect(page.locator('.pane .item.chosen')).toContainText('same.bin')
  const prompt = page.locator('dialog.prompt')
  await tool(page, '下载').click()
  await expect(prompt).toContainText('替换下载任务')
  await expect(prompt).toContainText(source)
  await prompt.getByRole('button', { name: '取消' }).click()
  // Both byte counts round to 512.0 KiB. Show what is actually missing.
  await expect(task(page)).toContainText('还剩 20 B')
  expect(calls).toHaveLength(2)
  expect(saved).toEqual([])
  await tool(page, '下载').click()
  const done = page.waitForEvent('download')
  await button(page, '替换并下载').click()
  expect(replacement.equals(await readFile((await (await done).path())!))).toBe(true)
  expect(calls[2]).toEqual({ node: '', path: source + '/其他/same.bin', revision: '', offset: 0 })
  expect(calls.map(c => c.offset)).toEqual([0, block, 0, block])
  await expect(task(page)).toHaveCount(0)
})

test('a changed member cannot produce a partial ZIP and restart fetches a fresh archive', async ({ page, request, baseURL, source }) => {
  const items = { 'a.txt': Buffer.from('first'), 'b.bin': randomBytes(block + 2) }
  await selectFiles(page, items)
  await interrupt(page, 'b.bin', block)
  const { calls, saved } = readLogs(page)
  await tool(page, '打包下载').click()
  await expect(task(page)).toContainText('下载中断')
  const headers = { Authorization: 'Bearer ' + token, Origin: baseURL! }
  const path = source + '/b.bin'
  expect((await request.post('/api/v1/files/delete', { headers, data: { path } })).ok()).toBe(true)
  const replacement = randomBytes(block + 2)
  await page.locator('.explorer input[type=file]').setInputFiles({ name: 'b.bin', mimeType: 'application/octet-stream', buffer: replacement })
  await expect(page.locator('.pane .item.chosen')).toHaveCount(1)
  await button(page, '继续下载').click()
  await expect(page.locator('.pane [role=alert]')).toContainText('文件已变化')
  await expect(task(page)).toHaveCount(0)
  await tool(page, '上级').click()
  await expect(page.locator('.pane [role=alert]')).toContainText(source)
  expect(saved).toEqual([])
  const done = page.waitForEvent('download')
  await button(page, '重新下载').click()
  await checkZip(await done, { ...items, 'b.bin': replacement })
  expect(calls.map(c => c.offset)).toEqual([0, 0, block, block, 0, 0, block])
  expect(saved).toHaveLength(1)
})

test('a login change on the final member prevents publishing previously collected files', async ({ page, request, baseURL, source }) => {
  const nextToken = 'browser-admin-b-token'
  expect((await request.post('/api/v1/plugins/cloud-desktop', {
    headers: { Authorization: 'Bearer ' + nextToken, Origin: baseURL! }, data: { enabled: true },
  })).ok()).toBe(true)
  await selectFiles(page, { 'a.txt': Buffer.from('previous'), 'b.txt': Buffer.from('last') })
  const { calls, saved } = readLogs(page)
  await page.route(pattern, async route => {
    if (route.request().postDataJSON().path !== source + '/b.txt') return route.continue()
    const response = await route.fetch()
    expect(response.ok()).toBe(true)
    await page.evaluate(value => sessionStorage.setItem('monitor.token', value), nextToken)
    await route.fulfill({ response })
  })
  await tool(page, '打包下载').click()
  await expect(page.locator('.pane .item.host')).toHaveCount(1)
  await expect(page.locator('.pane h2')).toHaveText('我的电脑')
  await expect(task(page)).toHaveCount(0)
  expect(calls).toHaveLength(2)
  expect(saved).toEqual([])
})

test('a folder refresh hitting the same-host file lock retries the listing once and preserves the download', async ({ page, source }) => {
  const body = randomBytes(block + 12)
  await selectFiles(page, { 'a.bin': body })
  let listings = 0
  const { release, wait } = await holdBlock(page, 0)
  await page.route('**/api/v1/files/list?*', route => {
    if (route.request().postDataJSON().path === source && ++listings === 1) {
      return route.fulfill({ status: 400, body: '文件操作进行中，请重试' })
    }
    return route.continue()
  })
  try {
    await tool(page, '下载').click()
    await wait()
    const blocked = page.waitForResponse(response => response.url().includes('/files/list?') && response.status() === 400)
    await button(page, '刷新').click()
    await blocked
    const done = page.waitForEvent('download')
    release()
    await expect(page.locator('.pane .item')).toHaveCount(2)
    expect(body.equals(await readFile((await (await done).path())!))).toBe(true)
    expect(listings).toBe(2)
    await expect(page.locator('.pane [role=alert]')).toHaveCount(0)
  } finally { release() }
})

test('the manifest follows the original batch through pause, navigation and resume', async ({ page, source }, info) => {
  if (info.project.name === 'mobile') await page.setViewportSize({ width: 320, height: 568 })
  const items = { 'a.txt': Buffer.from('done'), 'b.bin': randomBytes(block + 11), 'c.txt': Buffer.from('pending') }
  await selectFiles(page, items)
  const { calls, saved } = readLogs(page)
  const manifest = page.getByRole('dialog', { name: '下载清单', exact: true })
  const { release, wait } = await holdBlock(page, block)
  try {
    await tool(page, '打包下载').click()
    await wait()
    await button(page, '查看下载清单').click()
    await expect(manifest).toContainText('browser-test / ' + source)
    const rows = manifest.getByRole('listitem')
    await expect(rows).toHaveCount(3)
    await expect(rows.nth(0)).toContainText('已接收')
    await expect(rows.nth(1)).toContainText('下载中')
    await expect(rows.nth(2)).toContainText('等待中')
    await expect(manifest.locator('[aria-current=step]')).toContainText('b.bin')
    await manifest.getByRole('button', { name: '暂停下载' }).click()
    await expect(rows.nth(1)).toContainText('已暂停')
    await page.keyboard.press('Escape')
    await expect(manifest).toBeHidden()
  } finally { release() }
  await page.locator('.pane .item').filter({ hasText: '其他' }).dblclick()
  await expect(page.locator('.pane h2')).toHaveText('其他')
  await button(page, '查看下载清单').click()
  await expect(manifest).toContainText('已暂停')
  await expect(manifest.getByRole('button', { name: '返回来源' })).toBeInViewport()
  const bounds = await manifest.evaluate(el => [el.scrollWidth, el.clientWidth])
  expect(bounds[0]).toBe(bounds[1])
  await page.screenshot({ path: info.outputPath('manifest.png') })
  expect(saved).toEqual([])
  const done = page.waitForEvent('download')
  await manifest.getByRole('button', { name: '继续下载' }).click()
  await checkZip(await done, items)
  await expect(manifest).toHaveCount(0)
  await expect(page.locator('.pane h2')).toHaveText('其他')
  expect(calls.map(c => c.offset)).toEqual([0, 0, block, block, 0])
})

test('stopping a ZIP and returning to its source discards completed members and late replies', async ({ page, source }) => {
  const items = { 'a.txt': Buffer.from('complete'), 'b.bin': randomBytes(block + 21) }
  await selectFiles(page, items)
  const { calls, saved } = readLogs(page)
  const { release, wait } = await holdBlock(page, block)
  try {
    await tool(page, '打包下载').click()
    await wait()
    await tool(page, '上级').click()
    await button(page, '返回来源').click()
    await expect(page.locator('.pane h2')).toHaveText(source)
    await button(page, '停止下载').click()
    await expect(page.locator('.browser footer')).toContainText('已停止下载')
  } finally { release() }
  for (const name of Object.keys(items)) await page.getByRole('checkbox', { name: '选择 ' + name }).click()
  expect(saved).toEqual([])
  const done = page.waitForEvent('download')
  await tool(page, '打包下载').click()
  await checkZip(await done, items)
  expect(saved).toHaveLength(1)
  expect(calls.map(c => c.offset)).toEqual([0, 0, block, 0, 0, block])
})

test('continuing from a second host with identical paths never reads that host’s namesakes', async ({ page, source, request }) => {
  const localFiles = { 'a.txt': Buffer.from('local A'), 'b.txt': Buffer.from('local B') }
  const remoteFiles = { 'a.txt': Buffer.from('other A'), 'b.txt': Buffer.from('other B') }
  await selectFiles(page, localFiles)
  const inventory = await request.get('/api/v1/nodes', { headers: { Authorization: 'Bearer ' + token } })
  const { nodes, now }: NodesResponse = await inventory.json()
  const local = nodes.find(node => node.local)!
  const peer = { ...local, local: false, id: 'download-source', hostname: '远端来源' }
  await page.route('**/api/v1/nodes', route => route.fulfill({ json: { nodes: [local, peer], now } }))
  await page.route('**/api/v1/files/list?node=' + peer.id, route => route.fulfill({
    json: Object.entries(remoteFiles).map(([name, data]) => ({ name, kind: 'file', size: data.length, modified: 0 })),
  }))
  await page.route(pattern, route => {
    const req = route.request()
    if (new URL(req.url()).searchParams.get('node') !== peer.id) return route.continue()
    const file = req.postDataJSON().path.split('/').at(-1) as keyof typeof remoteFiles
    const data = remoteFiles[file]
    return route.fulfill({ json: { revision: file, size: data.length, data: data.toString('base64') } })
  })
  await page.goto('/?' + new URLSearchParams({ view: 'files', fileNode: peer.id, file: source + '/', token }))
  await expect(page.locator('.pane .item')).toHaveCount(2)
  await tool(page, '全选').click()
  await interrupt(page, 'b.txt', 0)
  const { calls, saved } = readLogs(page)
  await tool(page, '打包下载').click()
  await expect(task(page)).toContainText('下载中断')
  await page.getByRole('navigation', { name: '文件路径' }).getByRole('button', { name: '我的电脑' }).click()
  await page.locator('.pane .item.host').filter({ hasText: local.hostname }).click()
  const address = page.getByRole('textbox', { name: '地址' })
  await address.fill('/' + source)
  await address.press('Enter')
  await expect(page.locator('.pane .item')).toHaveCount(3)
  await expect(task(page)).toContainText(peer.hostname)
  expect(saved).toEqual([])
  const done = page.waitForEvent('download')
  await button(page, '继续下载').click()
  await checkZip(await done, remoteFiles)
  expect(calls.map(c => c.node)).toEqual([peer.id, peer.id, peer.id])
  expect(calls.map(c => c.path)).toEqual(['a.txt', 'b.txt', 'b.txt'].map(name => source + '/' + name))
  await expect(page.getByRole('navigation', { name: '文件路径' })).toContainText(local.hostname)
})

test('a foreground write uses the gap between two blocks and is never replayed', async ({ page, source }) => {
  const data = randomBytes(block + 5)
  await selectFiles(page, { 'sample.bin': data })
  const { calls, writes } = readLogs(page)
  const { wait, release } = await holdBlock(page, 0)
  let written = false
  let confirm!: () => void
  const gate = new Promise<void>(resolve => { confirm = resolve })
  await page.route('**/api/v1/files/mkdir?*', async route => {
    expect(route.request().postDataJSON().path).toBe(source + '/下载期间新建')
    const response = await route.fetch()
    expect(response.ok()).toBe(true)
    written = true
    await gate
    await route.fulfill({ response })
  })
  try {
    await tool(page, '下载').click()
    await wait()
    await tool(page, '新建文件夹').click()
    const prompt = page.locator('.prompt')
    await prompt.getByRole('textbox').fill('下载期间新建')
    await prompt.getByRole('button', { name: '确定' }).click()
    await expect(prompt).toContainText('保存中')
    expect(writes).toEqual([])
    release()
    await expect.poll(() => written).toBe(true)
    expect(calls.map(c => c.offset)).toEqual([0])
    const done = page.waitForEvent('download')
    confirm()
    await expect(page.locator('.pane .item.chosen')).toContainText('下载期间新建')
    expect(data.equals(await readFile((await (await done).path())!))).toBe(true)
    expect(calls.map(c => c.offset)).toEqual([0, block])
    expect(writes).toEqual(['mkdir'])
  } finally {
    release()
    confirm()
  }
})
