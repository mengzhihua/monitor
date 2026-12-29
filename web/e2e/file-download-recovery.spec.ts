import { randomBytes } from 'node:crypto'
import { readFile } from 'node:fs/promises'
import { expect, test, type Page } from '@playwright/test'

const token = 'browser-admin-token'
const otherToken = 'browser-admin-b-token'
const block = 512 * 1024
const pattern = '**/api/v1/files/read-chunk?*'
const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true })

test.beforeEach(async ({ request, baseURL }) => {
  for (const account of [token, otherToken]) {
    const response = await request.post('/api/v1/plugins/cloud-desktop', {
      headers: { Authorization: 'Bearer ' + account, Origin: baseURL! }, data: { enabled: true },
    })
    expect(response.ok()).toBe(true)
  }
})

async function openDownload(page: Page, name: string) {
  const data = randomBytes(block * 2 + 1)
  await page.goto('/?view=files&fileNode=local&file=/&token=' + token)
  const input = page.locator('.explorer input[type=file]')
  await expect(input).toBeEnabled()
  await input.setInputFiles({ name, mimeType: 'application/octet-stream', buffer: data })
  await page.locator('.pane .item').filter({ hasText: name }).click()
  const panel = page.getByRole('region', { name: '下载任务' })
  const saves: string[] = []
  const reads: { offset: string, revision: string }[] = []
  page.on('download', item => saves.push(item.suggestedFilename()))
  page.on('request', req => {
    if (new URL(req.url()).pathname === '/api/v1/files/read-chunk') {
      const { offset, revision } = req.postDataJSON()
      reads.push({ offset, revision })
    }
  })
  const offsets = () => reads.map(item => Number(item.offset))
  async function finish(action: string, expected = data) {
    expect(saves).toEqual([])
    const saved = page.waitForEvent('download')
    await button(page, action).click()
    expect(expected.equals(await readFile((await (await saved).path())!))).toBe(true)
    expect(saves).toEqual([name])
    await expect(panel).toHaveCount(0)
  }
  return { data, panel, saves, reads, offsets, finish }
}

test('a paused download keeps the last complete block on refresh and ignores a late response', async ({ page }, info) => {
  if (info.project.name === 'mobile') await page.setViewportSize({ width: 320, height: 568 })
  const name = 'pause-' + info.project.name + '-' + '项目资料'.repeat(12) + '.bin'
  const { panel, saves, reads, offsets, finish } = await openDownload(page, name)
  const task = page.locator('.taskbar').getByRole('button', { name: '文件管理' })
  let held = false
  let release!: () => void
  const gate = new Promise<void>(resolve => { release = resolve })
  await page.route(pattern, async route => {
    if (held || route.request().postDataJSON().offset !== String(block)) return route.continue()
    const response = await route.fetch()
    held = true
    await gate
    await route.fulfill({ response })
  })
  try {
    await button(page, '下载').click()
    await expect.poll(() => held).toBe(true)
    await expect(page.locator('.transfer-progress').getByText('50%', { exact: true })).toBeInViewport()
    await button(page, '最小化窗口').click()
    await expect(task).toContainText('50%')
    await task.click()
    await expect(button(page, '暂停下载')).toBeInViewport()
    await button(page, '暂停下载').click()
    await expect(panel).toContainText('下载已暂停')
  } finally {
    release()
  }
  await expect(panel).toContainText(name)
  await expect(panel).toContainText('512.0 KiB')
  expect((await page.locator('.pane').boundingBox())!.height).toBeGreaterThan(90)
  if (info.project.name === 'mobile') {
    // Keep the queue usable when rotating with an in-flight checkpoint.
    for (const viewport of [{ width: 690, height: 360 }, { width: 320, height: 568 }]) {
      await page.setViewportSize(viewport)
      await expect(page.locator('.pane')).toBeInViewport({ ratio: 0.85 })
      await expect(button(page, '继续下载')).toBeInViewport({ ratio: 0.95 })
    }
  }
  await button(page, '最小化窗口').click()
  await expect(task).toContainText('已暂停')
  await task.click()
  await button(page, '刷新').click()
  await page.getByRole('textbox', { name: '搜索' }).fill('没有匹配')
  await expect(page.locator('.pane .item')).toHaveCount(0)
  await expect(panel).toBeVisible()
  await expect(button(page, '继续下载')).toBeInViewport()
  expect(saves).toEqual([])
  expect(offsets()).toEqual([0, block])
  await finish('继续下载')
  await button(page, '最小化窗口').click()
  await expect(task).toHaveText('文件管理')
  expect(offsets()).toEqual([0, block, block, 2 * block])
  expect(reads[1]!.revision).toBeTruthy()
  expect(reads.slice(1).every(item => item.revision === reads[1]!.revision)).toBe(true)
})

test('network interruption followed by a busy host keeps progress and never rounds a partial download to 100%', async ({ page }, info) => {
  const { panel, reads, offsets, finish } = await openDownload(page, 'interrupt-' + info.project.name + '.bin')
  let attempt = 0
  await page.route(pattern, route => {
    if (route.request().postDataJSON().offset === String(block * 2)) {
      attempt++
      if (attempt === 1) return route.abort('connectionreset')
      if (attempt === 2) return route.fulfill({ status: 503, body: '文件服务暂时不可用' })
    }
    return route.continue()
  })
  await button(page, '下载').click()
  await expect(panel).toContainText('下载中断')
  await expect(panel).toContainText('99%')
  await button(page, '继续下载').click()
  await expect(panel).toContainText('文件服务暂时不可用')
  await finish('继续下载')
  expect(offsets()).toEqual([0, block, block * 2, block * 2, block * 2])
  expect(reads[1]!.revision).toBeTruthy()
  expect(reads.slice(1).every(r => r.revision === reads[1]!.revision)).toBe(true)
})

async function interruptOnce(page: Page) {
  let interrupted = false
  await page.route(pattern, route => {
    if (interrupted || route.request().postDataJSON().offset !== String(block)) return route.continue()
    interrupted = true
    return route.fulfill({ status: 400, body: 'agent disconnected\n' })
  })
  await button(page, '下载').click()
  const panel = page.getByRole('region', { name: '下载任务' })
  await expect(panel).toContainText('主机离线')
  await expect(panel).not.toContainText('/api/')
}

test('a replacement of the same size cannot inherit the downloaded prefix', async ({ page, request, baseURL }, info) => {
  const name = 'replaced-' + info.project.name + '.bin'
  const { panel, data, offsets, reads, finish } = await openDownload(page, name)
  await interruptOnce(page)
  const replacement = randomBytes(data.length)
  const headers = { Authorization: 'Bearer ' + token, Origin: baseURL! }
  const remove = await request.post('/api/v1/files/delete', { headers, data: { path: name } })
  expect(remove.ok()).toBe(true)
  await page.locator('.explorer input[type=file]').setInputFiles({
    name, mimeType: 'application/octet-stream', buffer: replacement,
  })
  await expect(page.locator('.pane .item.chosen')).toContainText(name)
  await button(page, '继续下载').click()
  await expect(page.locator('.pane').getByRole('alert')).toContainText('文件已变化')
  await expect(panel).toHaveCount(0)
  expect(offsets()).toEqual([0, block, block])
  expect(reads[2]!.revision).toBe(reads[1]!.revision)
  await page.getByRole('textbox', { name: '搜索' }).fill('没有匹配')
  await expect(page.locator('.pane .item')).toHaveCount(0)
  await finish('重新下载', replacement)
  expect(offsets()).toEqual([0, block, block, 0, block, block * 2])
  expect(reads[3]!.revision).toBe('')
  expect(reads[4]!.revision).not.toBe(reads[1]!.revision)
})

test('diagnostics preserve the paused file and a deliberate restart reads a new revision from zero', async ({ page }, info) => {
  const name = 'diagnose-' + info.project.name + '.bin'
  const { panel, offsets, reads, finish } = await openDownload(page, name)
  await interruptOnce(page)
  await panel.getByRole('button', { name: '诊断此目录' }).click()
  const diagnosis = page.getByRole('region', { name: '文件诊断' })
  await expect(diagnosis.getByLabel('目标主机').locator('option:checked')).toHaveText('browser-test')
  await expect(diagnosis.getByLabel('相对路径')).toHaveValue('.')
  const task = page.locator('.taskbar').getByRole('button', { name: '文件管理' })
  await expect(task).toContainText('待处理')
  await task.click()
  await expect(panel).toContainText(name)
  await finish('从头下载')
  expect(offsets()).toEqual([0, block, 0, block, block * 2])
  expect(reads[2]!.revision).toBe('')
})

test('permission denial and malformed responses drop the checkpoint without saving anything', async ({ page }, info) => {
  const { panel, offsets, finish } = await openDownload(page, 'denied-' + info.project.name + '.bin')
  await interruptOnce(page)
  await page.route(pattern, route => route.fulfill({ status: 403, body: '无权访问' }), { times: 1 })
  await button(page, '继续下载').click()
  const alert = page.locator('.pane').getByRole('alert')
  await expect(alert).toContainText('无权访问')
  await expect(panel).toHaveCount(0)
  await page.route(pattern, route => route.fulfill({ json: { revision: 'missing', size: 3, data: null } }), { times: 1 })
  await button(page, '下载').click()
  await expect(alert).toContainText('文件数据无效')
  await expect(panel).toHaveCount(0)
  expect(offsets()).toEqual([0, block, block, 0])
  await finish('下载')
  expect(offsets().slice(-3)).toEqual([0, block, block * 2])
})

for (const action of ['cancel', 'close window', 'switch account']) {
  test(action + ' clears the checkpoint even when opening the same file', async ({ page }, info) => {
    const name = action + '-' + info.project.name + '.bin'
    const { panel, offsets, finish } = await openDownload(page, name)
    await interruptOnce(page)
    if (action === 'cancel') {
      await button(page, '取消下载').click()
    } else {
      if (action === 'close window') {
        await button(page, '关闭窗口').click()
        await page.getByRole('region', { name: '桌面快捷方式' }).getByRole('button', { name: '我的电脑' }).click()
      } else {
        await page.evaluate(token => {
          const frame = document.createElement('iframe')
          frame.hidden = true
          document.body.appendChild(frame)
          frame.contentWindow!.sessionStorage.setItem('monitor.token', token)
        }, otherToken)
      }
      await page.locator('.pane .item.host').filter({ hasText: 'browser-test' }).click()
      await page.locator('.pane .item').filter({ hasText: name }).click()
    }
    await expect(panel).toHaveCount(0)
    await finish('下载')
    expect(offsets()).toEqual([0, block, 0, block, block * 2])
  })
}

test('a login change during the final response cannot publish the preceding account’s bytes', async ({ page }, info) => {
  const name = 'last-block-' + info.project.name + '.bin'
  const { panel, offsets, finish } = await openDownload(page, name)
  await interruptOnce(page)
  let change = true
  await page.route(pattern, async route => {
    if (!change || route.request().postDataJSON().offset !== String(block * 2)) return route.continue()
    change = false
    const response = await route.fetch()
    expect(response.ok()).toBe(true)
    // Same-window storage writes do not produce a storage event.
    await page.evaluate(value => sessionStorage.setItem('monitor.token', value), otherToken)
    await route.fulfill({ response })
  })
  await button(page, '继续下载').click()
  await page.locator('.pane .item.host').filter({ hasText: 'browser-test' }).click()
  await expect(panel).toHaveCount(0)
  await page.locator('.pane .item').filter({ hasText: name }).click()
  await finish('下载')
  expect(offsets()).toEqual([0, block, block, 2 * block, 0, block, 2 * block])
})

test('a pending upload and comparison do not consume a paused download', async ({ page }, info) => {
  const { panel, offsets, finish } = await openDownload(page, 'parallel-' + info.project.name + '.bin')
  await interruptOnce(page)
  const other = 'pending-' + info.project.name + '.bin'
  const queue = page.getByRole('region', { name: '上传队列' })
  let release!: () => void
  const gate = new Promise<void>(resolve => { release = resolve })
  let held = false
  await page.route('**/api/v1/files/upload-finish?*', async route => {
    expect((await route.fetch()).ok()).toBe(true)
    held = true
    await gate
    await route.abort('connectionreset')
  }, { times: 1 })
  try {
    await page.locator('.explorer input[type=file]').setInputFiles({
      name: other, mimeType: 'application/octet-stream', buffer: randomBytes(block + 1),
    })
    await expect.poll(() => held).toBe(true)
    await expect(page.getByRole('progressbar', { name: /正在上传/ })).toHaveAttribute('aria-valuenow', '99')
  } finally { release() }
  await expect(queue).toContainText(other)
  await expect(panel).toContainText('主机离线')
  await button(page, '核对内容').click()
  await expect(queue).toContainText('内容一致')
  await finish('继续下载')
  await expect(queue).toContainText('内容一致')
  expect(offsets()).toEqual([0, block, 0, block, block, block * 2])
  await button(page, '保留主机文件').click()
  await expect(queue).toHaveCount(0)
})
