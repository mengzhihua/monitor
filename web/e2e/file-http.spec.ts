import { readFile } from 'node:fs/promises'
import { expect, test, type APIRequestContext, type Page } from '@playwright/test'

// Keep the daemon private. A .test hostname exercises both a non-secure
// browser context and the server's non-loopback Host check without a DNS lookup.
test.use({ launchOptions: { args: ['--no-proxy-server', '--host-resolver-rules=MAP files.monitor.test 127.0.0.1'] } })
const option = '/api/v1/plugins/cloud-desktop'
const user = 'browser-admin-token'
const other = 'browser-admin-b-token'
const origin = (base: string) => base.replace('127.0.0.1', 'files.monitor.test')
const consent = (p: Page) => p.getByRole('checkbox', { name: /允许 HTTP 文件管理.*接受风险/ })
const open = (p: Page) => p.getByRole('button', { name: '打开云桌面' })
const desktop = (p: Page) => p.getByRole('region', { name: '桌面快捷方式' })
const headers = (base: string, token = user) => ({ Authorization: 'Bearer ' + token, Origin: base })

async function preference(request: APIRequestContext, base: string, enabled: boolean, token = user, allow_http = false) {
  const result = await request.post(option, { headers: headers(base, token), data: { enabled, allow_http } })
  expect(result.status()).toBe(200)
}

// Keep the actual request in Chromium (including its private .test mapping).
// Delay only delivery of the server response to the application.
async function holdReply(page: Page, path: string) {
  let release!: () => void
  const gate = new Promise<void>(resolve => { release = resolve })
  await page.exposeFunction('untilReleased', () => gate)
  await page.evaluate(target => {
    const send = window.fetch.bind(window)
    window.fetch = async (...args) => {
      const response = await send(...args)
      if (new URL(response.url).pathname === target) {
        await (window as typeof window & { untilReleased(): Promise<void> }).untilReleased()
      }
      return response
    }
  }, path)
  return release
}

test.beforeEach(async ({ request, baseURL }) => {
  await preference(request, baseURL!, false)
  await preference(request, baseURL!, false, other)
})

test.afterEach(async ({ request, baseURL }) => {
  await preference(request, baseURL!, false)
  await preference(request, baseURL!, false, other)
})

test('HTTP requires a deliberate opt-in and supports real uploads and downloads after a reload', async ({ page, baseURL }, info) => {
  const http = origin(baseURL!)
  await page.goto(http + '/?view=plugins&token=' + user)
  expect(await page.evaluate(() => window.isSecureContext)).toBe(false)
  await expect(consent(page)).not.toBeChecked()
  await expect(consent(page)).toHaveAccessibleDescription(/登录凭据.*文件内容.*篡改/)
  await expect(open(page)).toHaveCount(0)
  await page.route('**' + option, route => route.fulfill({ status: 503, body: '设置保存失败' }), { times: 1 })
  await consent(page).click()
  await expect(page.getByRole('region', { name: '个人插件' }).getByRole('alert')).toContainText('设置保存失败')
  await expect(consent(page)).not.toBeChecked()
  await expect(open(page)).toHaveCount(0)
  const save = page.waitForRequest(req => req.url().endsWith(option))
  await consent(page).check()
  expect((await save).postDataJSON()).toEqual({ enabled: true, allow_http: true })
  await expect(open(page)).toBeEnabled()
  await page.reload()
  await expect(consent(page)).toBeChecked()
  await open(page).click()
  await expect(page.getByRole('button', { name: 'HTTP 明文' })).toBeInViewport({ ratio: 1 })
  await desktop(page).getByRole('button', { name: '我的电脑' }).click()
  await page.locator('.item.host').first().click()
  await expect(page.getByRole('button', { name: '上传', exact: true })).toBeEnabled()
  const name = 'http-' + info.project.name + '.bin'
  const buffer = Buffer.alloc(600000, 123)
  await page.locator('.explorer input[type=file]').setInputFiles({ name, buffer, mimeType: 'application/octet-stream' })
  await page.locator('.item').filter({ hasText: name }).click()
  const download = page.waitForEvent('download')
  await page.getByRole('button', { name: '下载', exact: true }).click()
  expect(buffer.equals(await readFile(await (await download).path()))).toBe(true)
  await page.getByRole('button', { name: '删除', exact: true }).click()
  await page.getByRole('button', { name: '确认删除' }).click()
  await expect(page.locator('.item').filter({ hasText: name })).toHaveCount(0)
  await page.getByRole('button', { name: 'HTTP 明文' }).click()
  await expect(page.getByRole('heading', { name: '当前连接使用 HTTP 明文传输' })).toBeVisible()
})

test('an HTTP file link keeps its destination without reading the host before consent', async ({ page, request, baseURL }, info) => {
  const base = baseURL!
  const http = origin(base)
  const name = '交接说明 ' + info.project.name + '.txt'
  const text = '确认我已打开原来的分享链接'
  await preference(request, base, true)
  const files = (action: string, data: Record<string, string>) => request.post('/api/v1/files/' + action, { headers: headers(base), data })
  expect((await files('upload', { path: name, data: Buffer.from(text).toString('base64') })).ok()).toBe(true)
  const paths: string[] = []
  page.on('request', req => { if (req.url().includes('/api/v1/files/')) paths.push(new URL(req.url()).pathname) })
  const query = new URLSearchParams({ view: 'files', fileNode: 'local', file: name, token: user })
  await page.goto(http + '/?' + query)
  await expect(page.getByRole('region', { name: '文件管理连接设置' })).toBeVisible()
  await expect(desktop(page)).toHaveCount(0)
  expect(paths).toEqual([])
  // Saving unmounts the consent form, so verify the new desktop instead of
  // expecting a checkbox to remain on the page after the click.
  const saved = page.waitForResponse(response => response.url().endsWith(option))
  await consent(page).click()
  expect((await saved).status()).toBe(200)
  await expect(page.locator('.item').filter({ hasText: name })).toBeVisible()
  await expect(page.getByRole('button', { name: '打开 ' + name })).toBeEnabled()
  await page.getByRole('button', { name: '打开 ' + name }).click()
  await expect(page.locator('dialog pre')).toHaveText(text)
  await page.getByRole('button', { name: '关闭', exact: true }).click()
  expect(paths).toContain('/api/v1/files/read')
  expect(new URL(page.url()).searchParams.get('file')).toBe(name)
  await page.locator('.item').filter({ hasText: name }).click({ button: 'right' })
  await page.locator('.menu').getByRole('button', { name: '复制路径' }).click()
  const path = page.getByRole('textbox', { name: '文件路径', exact: true })
  await expect(path).toHaveValue('/' + name)
  await expect(page.locator('dialog.prompt')).toContainText('手动复制')
  expect(await path.evaluate((el: HTMLInputElement) => el.selectionStart === 0 && el.selectionEnd === el.value.length)).toBe(true)
  await page.getByRole('button', { name: '关闭', exact: true }).click()
  await page.getByRole('button', { name: '分享', exact: true }).click()
  const link = new URL(await page.getByRole('textbox', { name: '分享链接' }).inputValue())
  await expect(page.locator('dialog.prompt')).toContainText('手动复制')
  expect(link.origin).toBe(http)
  expect(link.searchParams.has('token')).toBe(false)
  expect(link.searchParams.get('file')).toBe(name)
  expect((await files('delete', { path: name })).ok()).toBe(true)
})

test('revocation closes the account’s HTTP desktop while loopback and other accounts stay open', async ({ page, browser, baseURL, request }) => {
  const base = baseURL!
  const http = origin(base)
  await preference(request, base, true, user, true)
  await preference(request, base, true, other, true)
  const context = await browser.newContext({ viewport: page.viewportSize() })
  try {
    const unencrypted = await context.newPage()
    const loopback = await context.newPage()
    const separate = await context.newPage()
    await unencrypted.goto(http + '/?view=files&token=' + user)
    await loopback.goto(base + '/?view=files&token=' + user)
    await separate.goto(http + '/?view=files&token=' + other)
    for (const p of [unencrypted, loopback, separate]) await expect(desktop(p)).toBeVisible()
    await expect(loopback.getByRole('button', { name: 'HTTP 明文' })).toHaveCount(0)
    await page.goto(http + '/?view=plugins&token=' + user)
    await expect(consent(page)).toBeChecked()
    await consent(page).uncheck()
    await expect(open(page)).toHaveCount(0)
    await expect(page.getByRole('checkbox', { name: '启用云桌面' })).toBeChecked()
    await expect(page.getByRole('checkbox', { name: '启用云桌面' })).toBeDisabled()
    await expect(consent(unencrypted)).toBeVisible()
    await expect(desktop(unencrypted)).toHaveCount(0)
    await expect(desktop(loopback)).toBeVisible()
    await expect(desktop(separate)).toBeVisible()
    await page.reload()
    await expect(consent(page)).not.toBeChecked()
    await consent(page).check()
    await expect(desktop(unencrypted)).toBeVisible()
    await page.getByRole('checkbox', { name: '启用云桌面' }).click()
    await expect(consent(unencrypted)).not.toBeChecked()
    await expect(desktop(loopback)).toHaveCount(0)
    await expect(desktop(separate)).toBeVisible()
  } finally { await context.close() }
})

test('revoking HTTP during an upload cleans up only the staged file', async ({ page, baseURL, request }, info) => {
  const base = baseURL!
  await preference(request, base, true, user, true)
  await page.goto(origin(base) + '/?view=files&fileNode=local&file=/&token=' + user)
  const input = page.locator('.explorer input[type=file]')
  await expect(input).toBeEnabled()
  const name = 'in-flight-http-' + info.project.name + '.bin'
  const actions: string[] = []
  page.on('request', req => {
    const path = new URL(req.url()).pathname
    if (path.startsWith('/api/v1/files/upload')) actions.push(path.split('/').at(-1)!)
  })
  const release = await holdReply(page, '/api/v1/files/upload-start')
  try {
    const started = page.waitForResponse(response => response.url().includes('/files/upload-start?'))
    await input.setInputFiles({ name, buffer: Buffer.alloc(700000, 95), mimeType: 'application/octet-stream' })
    expect((await started).status()).toBe(200)
    await preference(request, base, true, user, false)
    await expect(consent(page)).toBeVisible()
    const cancelled = page.waitForResponse(response => response.url().includes('/files/upload-cancel?'))
    release()
    expect((await cancelled).status()).toBe(200)
    expect(actions).toEqual(['upload-start', 'upload-cancel'])
    const list = await request.post('/api/v1/files/list', { headers: headers(base), data: { path: '.' } })
    expect(list.ok()).toBe(true)
    expect(await list.text()).not.toContain(name)
  } finally { release() }
})

test('a late HTTP enable response cannot undo a newer live revocation', async ({ page, baseURL, request }) => {
  const base = baseURL!
  await page.goto(origin(base) + '/?view=plugins&token=' + user)
  const release = await holdReply(page, option)
  try {
    await consent(page).click()
    await expect(open(page)).toBeVisible()
    await expect(open(page)).toBeDisabled()
    await preference(request, base, true, user, false)
    await expect(open(page)).toHaveCount(0)
    release()
    await expect(consent(page)).toBeEnabled()
    await expect(consent(page)).not.toBeChecked()
    await expect(open(page)).toHaveCount(0)
  } finally { release() }
})
