import { createServer } from 'node:http'
import { expect, test, type APIRequestContext, type Locator, type Page } from '@playwright/test'

const user = 'browser-admin-token'
const other = 'browser-admin-b-token'
const home = '/?view=files&token=' + user
const desktop = (p: Page) => p.getByRole('region', { name: '桌面快捷方式' })
const win = (p: Page) => p.getByRole('region', { name: '应用窗口' })
const button = (target: Locator, name: string) => target.getByRole('button', { name, exact: true })
const application = (p: Page, name: string) => button(desktop(p), name)
const task = (p: Page, name: string) => button(p.locator('.tasks'), name)
const headers = (base: string, token = user) => ({ Authorization: 'Bearer ' + token, Origin: base })

async function enable(request: APIRequestContext, base: string, enabled: boolean, token = user) {
  const res = await request.post('/api/v1/plugins/cloud-desktop', { headers: headers(base, token), data: { enabled } })
  expect(res.status()).toBe(200)
}
async function mkdir(request: APIRequestContext, base: string, path: string) {
  const res = await request.post('/api/v1/files/mkdir', { headers: headers(base), data: { path } })
  expect(res.status()).toBe(200)
}
async function folderApps(page: Page) {
  await win(page).getByRole('button', { name: /目录应用/ }).click()
  return page.locator('.pane .menu')
}
async function fits(el: Locator) {
  await expect(el).toBeVisible()
  expect(await el.evaluate(e => e.scrollWidth - e.clientWidth)).toBeLessThanOrEqual(2)
}

test.beforeEach(async ({ request, baseURL }) => { await enable(request, baseURL!, true) })
test.afterEach(async ({ request, baseURL }) => { await enable(request, baseURL!, false) })

test('app center is lazy, searchable, account scoped and revocable under the monitor path', async ({ page, request, baseURL }, info) => {
  if (info.project.name === 'mobile') await page.setViewportSize({ width: 320, height: 680 })
  const calls: string[] = []
  page.on('request', req => {
    const url = new URL(req.url())
    if (/\/(containers|storage|shares|downloads|resource-monitor|webdav)$/.test(url.pathname)) calls.push(url.pathname)
  })
  // Forward the /mon/ entry without changing the document origin or its browser URL.
  await page.route('**/mon/**', async route => {
    const url = new URL(route.request().url())
    url.pathname = url.pathname.slice(4)
    await route.continue({ url: url.href })
  })
  await page.goto('/mon' + home)
  await expect(application(page, 'Docker 容器')).toBeVisible()
  await expect(desktop(page).locator('.host-card')).toContainText('browser-test')
  await page.screenshot({ path: info.outputPath('desktop.png'), scale: 'css' })
  await application(page, '应用中心').click()
  const center = win(page).getByRole('region', { name: '应用中心' })
  const query = center.getByRole('searchbox')
  const cards = center.getByRole('article')
  expect(await cards.count()).toBeGreaterThan(40)
  await fits(center)
  await page.screenshot({ path: info.outputPath('launcher.png'), scale: 'css' })
  await button(center, '桌面工具').click()
  await expect(button(center, '打开文件管理')).toBeVisible()
  await expect(button(center, '打开空间分析')).toBeVisible()
  await button(center, '监控工作台').click()
  await expect(button(center, '转到监控工作台 指标图表')).toBeVisible()
  await button(center, '文件服务').click()
  await expect(button(center, '打开Docker 容器')).toHaveCount(0)
  await query.fill('no-such-app')
  await expect(center).toContainText('未找到匹配的应用')
  await query.press('Escape')
  await query.fill('webDAV')
  await expect(cards).toHaveCount(1)
  await button(center, '固定到桌面WebDAV').click()
  expect(calls).toEqual([])
  await query.press('Enter')
  await expect(win(page).getByRole('region', { name: 'WebDAV' })).toBeVisible()
  await expect(win(page)).toContainText('本机 · browser-test')
  await button(win(page), '最小化窗口').click()
  await expect(application(page, 'WebDAV')).toBeVisible()
  await task(page, '应用中心').click()
  await expect(query).toHaveValue('webDAV')
  await expect(cards).toContainText('已打开')
  await expect(page).toHaveURL(/\/mon\/\?view=files$/)
  await page.reload()
  await expect(application(page, 'WebDAV')).toBeVisible()
  await enable(request, baseURL!, true, other)
  try {
    await page.goto('/mon/?view=files&token=' + other)
    await expect(application(page, 'Docker 容器')).toBeVisible()
    await expect(application(page, 'WebDAV')).toHaveCount(0)
  } finally { await enable(request, baseURL!, false, other) }
  await page.goto('/mon' + home)
  await application(page, 'WebDAV').click()
  await button(win(page), '取消固定到桌面').click()
  await button(win(page), '最小化窗口').click()
  await expect(application(page, 'WebDAV')).toHaveCount(0)
  await expect(task(page, 'WebDAV')).toBeVisible()
  await enable(request, baseURL!, false)
  await expect(page.locator('.explorer')).toHaveCount(0, { timeout: 12000 })
  await expect(task(page, 'WebDAV')).toHaveCount(0)
})

test('changing credentials in place closes desktop apps and rechecks pins and access before showing the next account', async ({ page, request, baseURL }) => {
  const switchAccount = (token: string) => page.evaluate(value => {
    const frame = document.createElement('iframe')
    frame.hidden = true
    document.body.appendChild(frame)
    frame.contentWindow!.sessionStorage.setItem('monitor.token', value)
  }, token)
  await enable(request, baseURL!, true, other)
  try {
    await page.goto(home)
    await application(page, '应用中心').click()
    await button(win(page), '固定到桌面WebDAV').click()
    await button(win(page), '打开WebDAV').click()
    await expect(win(page).getByRole('region', { name: 'WebDAV' })).toBeVisible()
    await button(win(page), '最小化窗口').click()
    await expect(application(page, 'WebDAV')).toBeVisible()
    await application(page, 'Docker 容器').click()
    await expect(win(page).getByRole('region', { name: '本机容器' })).toBeVisible()
    // Losing the first account check must leave no clickable shortcuts from the old account.
    await page.route('**/api/v1/info', route => route.fulfill({ status: 503 }), { times: 1 })
    const failed = page.waitForResponse(res => res.url().endsWith('/api/v1/info') && res.status() === 503)
    await switchAccount(other)
    await failed
    await expect(page.locator('.desktop-shell')).toBeHidden()
    await expect(page.locator('.desktop-application')).toHaveCount(0)
    await page.getByRole('button', { name: '重新验证' }).click()
    await expect(application(page, 'Docker 容器')).toBeVisible()
    await expect(application(page, 'WebDAV')).toHaveCount(0)
    await expect(task(page, 'WebDAV')).toHaveCount(0)
    await expect(task(page, 'Docker 容器')).toHaveCount(0)
    await switchAccount(user)
    await expect(application(page, 'WebDAV')).toBeVisible()
    await switchAccount('browser-viewer-token')
    await expect(page.locator('.explorer')).toHaveCount(0)
  } finally { await enable(request, baseURL!, false, other) }
})

test('Docker filters, confirmations, single submission, recovery and mapped bind mounts', async ({ page, request, baseURL }, info) => {
  const dir = '服务数据-' + info.project.name
  await mkdir(request, baseURL!, dir)
  const actions: string[] = []
  let status = 200
  let running = true
  let reads = 0
  await page.route('**/api/v1/containers', route => {
    reads++
    if (status !== 200) return route.fulfill({ status, body: '读取失败' })
    return route.fulfill({ json: { available: true, containers: [
      {
        id: '12345678abcd', name: 'gallery', image: 'photos:latest', project: 'home', service: 'web',
        state: running ? 'running' : 'exited', status: running ? 'Up 2 hours' : 'Exited', created: 1762315501,
        ports: [{ address: '::', host: 8080, container: 80, protocol: 'tcp' }],
        mounts: [{ type: 'bind', target: '/photos', read_only: true, file_path: dir },
          { type: 'volume', target: '/cache', read_only: false }, { type: 'bind', target: '/etc/config', read_only: true }],
      },
      { id: '12345678abce', name: 'sync', image: 'sync:v1', project: 'tools', state: 'exited', status: 'Exited',
        mounts: [{ type: 'bind', target: '/sync', read_only: false, file_path: dir + '-other' }] },
      { id: '12345678abcf', name: 'indexer', image: 'search:v2', project: 'home', state: 'paused', status: 'Paused' },
    ] } })
  })
  await page.route('**/api/v1/containers/*/*', route => {
    const req = route.request()
    const path = new URL(req.url()).pathname
    actions.push(req.method() + ' ' + path)
    if (path.endsWith('/restart')) return route.abort()
    running = path.endsWith('/start')
    return route.fulfill({ json: { ok: true } })
  })
  await page.goto(home)
  await application(page, 'Docker 容器').click()
  const panel = win(page).getByRole('region', { name: '本机容器' })
  const app = panel.getByRole('article', { name: 'gallery' })
  await expect(panel.getByRole('article')).toHaveCount(3)
  await expect(panel.getByRole('article', { name: 'indexer' }).getByRole('button')).toHaveCount(0)
  await panel.getByLabel('Compose 项目').selectOption('home')
  await button(panel, '运行中 1').click()
  await expect(panel.getByRole('article')).toHaveCount(1)
  await app.locator('summary').click()
  await expect(app).toContainText('[::]:8080 → 80/tcp')
  await expect(app).toContainText('只读')
  await expect(app.getByRole('button', { name: '定位挂载' })).toHaveCount(1)
  await fits(win(page).locator('.workspace:visible'))
  await page.screenshot({ path: info.outputPath('docker-fixture.png'), scale: 'css' })
  await panel.getByRole('searchbox').fill('8080')
  await button(win(page), '最小化窗口').click()
  await task(page, 'Docker 容器').click()
  await expect(panel.getByRole('searchbox')).toHaveValue('8080')
  await expect.poll(() => reads).toBe(2)
  page.once('dialog', d => d.dismiss())
  await button(app, '停止').click()
  expect(actions).toEqual([])
  await button(panel, '全部 1').click()
  page.once('dialog', d => d.accept())
  await button(app, '停止').click()
  await expect(app).toContainText('已停止')
  page.once('dialog', d => d.accept())
  await button(app, '启动').click()
  await expect(app).toContainText('运行中')
  page.once('dialog', d => d.accept())
  await button(app, '重启').click()
  await expect(panel.getByRole('alert')).toContainText('核对')
  await expect(button(app, '重启')).toBeDisabled()
  await button(panel, '刷新').click()
  await expect(button(app, '重启')).toBeEnabled()
  expect(actions).toEqual(['stop', 'start', 'restart'].map(action => 'POST /api/v1/containers/12345678abcd/' + action))
  await button(app, '定位挂载').click()
  await expect(page.locator('.pane .item.chosen')).toContainText(dir)
  await page.locator('.pane .item.chosen').dblclick()
  await expect(page.locator('.pane h2')).toHaveText(dir)
  await button(await folderApps(page), 'Docker 容器').click()
  await button(panel, '仅关联容器 1').click()
  await expect(panel.getByRole('article')).toHaveCount(1)
  await expect(app).toContainText('目录关联')
  await expect(panel.getByRole('searchbox')).toHaveValue('')
  await expect(button(app, '重启')).toBeEnabled()
  status = 503
  await button(panel, '刷新').click()
  await expect(panel.getByRole('alert')).toContainText('读取失败')
  await expect(button(app, '停止')).toBeDisabled()
  status = 403
  await button(panel, '刷新').click()
  await expect(panel.getByRole('article')).toHaveCount(0)
})

test('real folder backup restores alongside the source and URL download locates its result', async ({ page, request, baseURL }, info) => {
  const dir = '资料-' + info.project.name
  const name = '周报 01.txt'
  await mkdir(request, baseURL!, dir)
  await mkdir(request, baseURL!, dir + '/内容')
  await page.goto(home + '&fileNode=local&file=' + encodeURIComponent(dir + '/'))
  await expect(page.locator('.pane h2')).toHaveText(dir)
  await expect(page.locator('.pane .item')).toContainText('内容')
  const menu = await folderApps(page)
  await expect(button(menu, 'Docker 容器')).toBeVisible()
  await page.screenshot({ path: info.outputPath('folder-apps.png'), scale: 'css' })
  await page.keyboard.press('Escape')
  await expect(menu).toHaveCount(0)
  await expect(win(page).getByRole('button', { name: /目录应用/ })).toBeFocused()
  await button(await folderApps(page), '备份此目录').click()
  const backup = win(page).getByRole('region', { name: '文件备份' })
  await expect(backup.getByRole('textbox', { name: '目录路径' })).toHaveValue(dir)
  await button(backup, '创建备份').click()
  await expect(backup).toContainText('已备份 /' + dir)
  page.once('dialog', d => d.accept())
  await button(backup.locator('li').filter({ hasText: dir }), '恢复').click()
  const copy = dir + ' 副本'
  await expect(backup).toContainText('已恢复到 /' + copy)
  await button(backup, '打开恢复目录').click()
  await expect(page.locator('.pane h2')).toHaveText(copy)
  await expect(page.locator('.pane .item')).toContainText('内容')
  await button(await folderApps(page), '下载到此处').click()
  const downloads = win(page).getByRole('region', { name: '下载中心' })
  await expect(downloads).toContainText('保存目录 · /' + copy)
  const server = createServer((_req, res) => res.end('sample text'))
  await new Promise<void>(resolve => server.listen(0, '127.0.0.1', resolve))
  try {
    const address = server.address()
    if (!address || typeof address === 'string') throw Error('Missing fixture address')
    await downloads.getByLabel('下载地址').fill('http://127.0.0.1:' + address.port + '/' + encodeURIComponent(name))
    const input = downloads.getByLabel('保存路径')
    await input.fill('../escape')
    await button(downloads, '开始下载').click()
    await expect(downloads.getByRole('alert')).toContainText('当前目录内')
    await input.clear()
    await button(downloads, '开始下载').click()
    const job = downloads.locator('li').filter({ hasText: copy + '/' + name })
    await expect(job).toContainText('已完成', { timeout: 10000 })
    await button(job, '定位文件').click()
    await expect(page.locator('.pane h2')).toHaveText(copy)
    await expect(page.locator('.pane .item.chosen')).toContainText(name)
    const file = await request.post('/api/v1/files/read', { headers: headers(baseURL!), data: { path: copy + '/' + name } })
    expect(file.status()).toBe(200)
    expect(await file.text()).toContain(Buffer.from('sample text').toString('base64'))
  } finally { server.closeAllConnections(); server.close() }

  await task(page, '文件备份').click()
  const saved = backup.locator('li').filter({ hasText: dir })
  await expect(backup).toContainText('份备份 · 共')
  page.once('dialog', d => d.dismiss())
  await button(saved, '删除备份').click()
  await expect(saved).toHaveCount(1)
  page.once('dialog', d => d.accept())
  await button(saved, '删除备份').click()
  await expect(backup).toContainText('已删除 /' + dir)
  await expect(saved).toHaveCount(0)
  for (const folder of [dir, copy]) {
    const check = await request.post('/api/v1/files/list', { headers: headers(baseURL!), data: { path: folder } })
    expect(check.status()).toBe(200)
    expect(await check.text()).toContain('内容')
  }
})

test('remote backup retains the selected Agent for every request and return link', async ({ page }) => {
  const id = 'edge+01'
  await page.route('**/api/v1/nodes', async route => {
    const response = await route.fetch()
    const json = await response.json()
    json.nodes.push({ ...json.nodes[0], id, hostname: '边缘主机', local: false })
    await route.fulfill({ response, json })
  })
  const events: string[] = []
  let created = false
  const record = { id: 'one', name: 'docs', path: 'docs', created: 1727350000, size: 300 }
  await page.route('**/api/v1/files/**', async route => {
    const url = new URL(route.request().url())
    const action = url.pathname.split('/').pop()!
    const node = url.searchParams.get('node')
    if (action.startsWith('backup-')) events.push(action + '@' + node)
    if (node !== id) return route.continue()
    if (action === 'list') {
      const path = route.request().postDataJSON().path
      return route.fulfill({ json: { items: [{ name: path + '.txt', kind: 'file', size: 10, modified: 1700000000 }], count: 1, batch: 1, batches: 1 } })
    }
    if (action === 'backup-create') {
      expect(route.request().postDataJSON().path).toBe('docs')
      created = true
      return route.fulfill({ json: record })
    }
    if (action === 'backup-list') return route.fulfill({ json: created ? [record] : [] })
    if (action === 'backup-restore') return route.fulfill({ json: { path: 'docs 副本' } })
    return route.fulfill({ json: {} })
  })
  await page.goto(home + '&fileNode=' + encodeURIComponent(id) + '&file=docs/')
  await expect(page.locator('.pane .item')).toContainText('docs.txt')
  await expect(win(page).getByRole('button', { name: /目录应用|下载到此处/ })).toHaveCount(0)
  await button(win(page), '备份此目录').click()
  const backup = win(page).getByRole('region', { name: '文件备份' })
  await expect(win(page)).toContainText('远程 · 边缘主机')
  await expect(backup.getByRole('textbox')).toHaveValue('docs')
  await button(backup, '创建备份').click()
  page.once('dialog', d => d.accept())
  await button(backup, '恢复').click()
  await button(backup, '打开恢复目录').click()
  await expect(page.locator('.pane .item')).toContainText('docs 副本.txt')
  expect(events).toEqual(['list', 'create', 'list', 'restore'].map(name => 'backup-' + name + '@' + id))
  await task(page, '文件备份').click()
  await button(win(page), '切回本机').click()
  await expect(win(page)).toContainText('本机 · browser-test')
  await expect(backup.getByRole('textbox')).toHaveValue('')
  await expect.poll(() => events.at(-1)).toBe('backup-list@null')
  await expect(backup).not.toContainText('边缘主机')
})

test('storage, media and shares link back to authorized files without leaving the desktop', async ({ page, request, baseURL }, info) => {
  const dir = '相册-' + info.project.name
  await mkdir(request, baseURL!, dir)
  const png = await page.evaluate(() => {
    const image = document.createElement('canvas')
    image.width = image.height = 4
    return image.toDataURL('image/png').split(',')[1]!
  })
  // 100 ms of silent 8 kHz PCM. Exercise decoding without starting playback.
  const wav = Buffer.concat([
    Buffer.from('524946464403000057415645666d74201000000001000100401f0000401f0000010008006461746120030000', 'hex'),
    Buffer.alloc(800, 128),
  ]).toString('base64')
  for (const [name, data] of [['照片.png', png], ['声音.wav', wav]]) {
    const response = await request.post('/api/v1/files/upload', {
      headers: headers(baseURL!), data: { path: dir + '/' + name, data },
    })
    expect(response.status()).toBe(200)
  }
  await page.route('**/api/v1/shares', route => route.fulfill({ json: {
    file_root: '/files', users: [], services: [], certificate: { configured: false },
    smb_shares: [{ name: '相册', path: '/files/' + dir, file_path: dir }, { name: '其他', path: '/other' }],
    nfs_exports: [{ path: '/files', clients: 'local', file_path: '.' }],
  } }))
  await page.goto(home)
  await application(page, '存储管理').click()
  await button(win(page), '打开空间分析').click()
  await expect(win(page).locator('.titlebar')).toContainText('空间分析')
  await button(win(page), '最小化窗口').click()
  await application(page, '共享与安全').click()
  const shares = win(page).getByRole('region', { name: '共享与安全' })
  await expect(button(shares, '在文件管理中打开')).toHaveCount(2)
  await button(shares.locator('li').filter({ hasText: dir }), '在文件管理中打开').click()
  await expect(page.locator('.pane h2')).toHaveText(dir)
  for (const [app, file] of [['照片', '照片.png'], ['影音', '声音.wav']] as const) {
    await button(win(page), '最小化窗口').click()
    await application(page, app).click()
    const library = win(page).getByRole('region', { name: app, exact: true })
    const card = library.locator('.card').filter({ hasText: dir + '/' + file })
    if (app === '照片') await expect(card.getByRole('img')).toHaveJSProperty('complete', true)
    await card.click()
    if (app === '照片') await expect(library.getByRole('img', { name: '照片预览' })).toHaveJSProperty('naturalWidth', 4)
    else await expect(library.locator('audio')).toHaveJSProperty('duration', 0.1)
    await button(library, '定位文件').click()
    await expect(page.locator('.pane .item.chosen')).toContainText(file)
  }
})

test('minimized resource and download windows pause their polling and retain state', async ({ page }) => {
  const now = new Date()
  await page.clock.install({ time: new Date(now.getTime() - 60000) })
  await page.clock.pauseAt(now)
  let live = 0, jobs = 0
  const sample = { captured_at: 1800000000, update_every: 1, readings: { 'system.cpu': { at: 1800000000, values: { idle: 25 } } } }
  await page.route('**/api/v1/resource-monitor', route => route.fulfill({ json: {
    ...sample, cpu_percent: 75, memory_used: 1, memory_total: 4, memory_percent: 25, disks: [], networks: [], processes: [],
  } }))
  await page.route('**/api/v1/resource-monitor/live', route => {
    live++
    return route.fulfill({ json: sample })
  })
  await page.route('**/api/v1/downloads', route => {
    jobs++
    return route.fulfill({ json: { jobs: [{ id: 'a', state: 'running', path: 'data.zip', url: 'http://example.test', written: 80, size: 160 }] } })
  })
  await page.goto(home)
  await application(page, '资源监视器').click()
  await expect(win(page).getByRole('region', { name: '资源监视器' })).toContainText('CPU 使用率')
  await page.clock.fastForward(3000)
  await expect.poll(() => live).toBe(1)
  await button(win(page), '最小化窗口').click()
  await application(page, '下载中心').click()
  await expect(win(page).getByRole('progressbar', { name: 'data.zip 下载进度' })).toHaveAttribute('value', '80')
  await win(page).getByLabel('保存路径').fill('draft.txt')
  await button(win(page), '最小化窗口').click()
  await page.clock.fastForward(15000)
  expect([live, jobs]).toEqual([1, 1])
  await task(page, '资源监视器').click()
  await expect.poll(() => live).toBe(2)
  await task(page, '下载中心').click()
  await expect(win(page).getByLabel('保存路径')).toHaveValue('draft.txt')
  await expect.poll(() => jobs).toBe(2)
  await button(win(page), '关闭窗口').click()
  await page.clock.fastForward(15000)
  expect([live, jobs]).toEqual([2, 2])
})

test('installed plugin disappearance removes even a pinned minimized window and the desktop links back to monitoring', async ({ page }) => {
  let installed = true
  let tickets = 0
  // The browser fixture explicitly disables the plugin daemon. Advertise only
  // the catalog supplied below, while retaining the real desktop permissions.
  await page.route('**/api/v1/info', async route => {
    const response = await route.fetch()
    const json = await response.json()
    json.platform.capabilities = ['plugins.catalog.v1']
    await route.fulfill({ response, json })
  })
  const manifest = { id: 'nas-test', name: '本机扩展', capabilities: ['ui'], ui: { entry: 'index.html' } }
  await page.route('**/api/v1/plugins', route => route.fulfill({ json: {
    schema_version: 1, revision: installed ? 1 : 2, running: true, plugins: installed ? [{ name: manifest.id, manifest }] : [], diagnostics: [],
  } }))
  await page.route('**/api/v1/plugins/ui-ticket', route => {
    expect(route.request().postDataJSON()).toEqual({ id: manifest.id })
    tickets++
    return route.fulfill({ json: { url: '/desktop-fixture.html' } })
  })
  await page.route('**/desktop-fixture.html', route => route.fulfill({ contentType: 'text/html', body: '<h1>Fixture panel</h1>' }))
  await page.goto(home)
  await application(page, '应用中心').click()
  const center = win(page).getByRole('region', { name: '应用中心' })
  await button(center, '固定到桌面本机扩展').click()
  expect(tickets).toBe(0)
  await button(center, '打开本机扩展').click()
  await expect(win(page).frameLocator('iframe').getByRole('heading', { name: 'Fixture panel' })).toBeVisible()
  await button(win(page), '最小化窗口').click()
  await expect(application(page, '本机扩展')).toBeVisible()
  installed = false
  await expect(task(page, '本机扩展')).toHaveCount(0, { timeout: 12000 })
  await expect(application(page, '本机扩展')).toHaveCount(0)
  await expect(page.locator('.explorer iframe')).toHaveCount(0)
  expect(tickets).toBe(1)
  await task(page, '应用中心').click()
  await center.getByRole('searchbox').fill('运维总览')
  await button(center, '转到监控工作台 运维总览').click()
  await expect(page).toHaveURL(/view=operations/)
  await expect(page.locator('.explorer')).toHaveCount(0)
})
