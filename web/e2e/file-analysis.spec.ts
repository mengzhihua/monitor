import { expect, test, type APIRequestContext } from '@playwright/test'
import { readFile } from 'node:fs/promises'

const headers = (origin: string) => ({ Authorization: 'Bearer browser-admin-token', Origin: origin })
async function plugin(request: APIRequestContext, origin: string, enabled: boolean) {
  const response = await request.post('/api/v1/plugins/cloud-desktop', { headers: headers(origin), data: { enabled } })
  expect(response.status()).toBe(200)
}
test.beforeEach(async ({ request, baseURL }) => plugin(request, baseURL!, true))

test('analyze a real managed directory, export, filter, drill down and locate a live file', async ({ page, request, baseURL }, info) => {
  const folder = 'analysis-' + info.project.name
  async function write(action: string, path: string, contents?: string, overwrite = false) {
    const response = await request.post('/api/v1/files/' + action, {
      headers: headers(baseURL!),
      data: { path, data: contents && Buffer.from(contents).toString('base64'), overwrite: overwrite ? '1' : '0' },
    })
    expect(response.status()).toBe(200)
  }
  const media = folder + '/媒体'
  const movie = media + '/花园.MKV'
  const formula = '=SUM(1,2)'
  await write('mkdir', folder)
  for (const dir of ['媒体', '文档', '素材', formula]) await write('mkdir', folder + '/' + dir)
  await write('upload', movie, 'a'.repeat(129013))
  await write('upload', media + '/封面.JPG', 'b'.repeat(24020))
  await write('upload', folder + '/文档/工作记录.pdf', 'c'.repeat(51089))
  await write('upload', folder + '/素材/现场录音.wav', 'd'.repeat(17010))
  await write('upload', folder + '/' + formula + '/empty.txt', '')
  await write('upload', folder + '/archive.tar.gz', 'e'.repeat(29333))
  await page.goto('/?view=files&fileNode=local&file=' + folder + '/&token=browser-admin-token')
  await page.getByRole('button', { name: '分析此目录' }).click()
  const panel = page.getByRole('region', { name: '空间分析', exact: true })
  const button = (name: string) => panel.getByRole('button', { name, exact: true })
  const results = panel.getByRole('region', { name: '文件榜单' })
  await expect(panel.getByRole('region', { name: '文件类型分布' })).toContainText('6 个文件')
  await expect(results.locator('.entry').first()).toContainText('花园.MKV')
  await expect(results.locator('.entry')).toHaveCount(6)
  expect(await panel.evaluate(el => el.scrollWidth <= el.clientWidth + 1)).toBe(true)
  await page.screenshot({ path: info.outputPath('analysis.png') })
  const download = page.waitForEvent('download')
  await button('导出 CSV').click()
  const csv = await readFile(await (await download).path(), 'utf8')
  expect(csv).toContain('"合计","/' + folder + '",6,250465')
  expect(csv).toContain('"子目录","\'=SUM(1,2)"')
  expect(csv).toContain(movie)
  expect(csv).not.toContain('aaaaaaaa')
  await button('最久未改').click()
  await expect(button('最久未改')).toHaveAttribute('aria-pressed', 'true')
  await button('最近修改').click()
  await button('高级筛选').click()
  const form = panel.getByRole('form', { name: '分析筛选' })
  await form.getByLabel('文件名包含').fill('花园')
  await form.getByLabel('文件类型').selectOption('video')
  await form.getByLabel('扩展名').fill('.mkv')
  await form.getByLabel('最小值').fill('2')
  await form.getByLabel('最大值').fill('1')
  await button('应用筛选').click()
  await expect(form.getByRole('alert')).toContainText('最小文件')
  await form.getByLabel('最小值').fill('0.1')
  await form.getByLabel('修改日期从').fill('2000-01-01')
  await form.getByLabel('修改日期至').fill('2099-12-31')
  await button('应用筛选').click()
  await expect(results.locator('.entry')).toHaveCount(1)
  await button('清除筛选').click()
  await expect(results.locator('.entry')).toHaveCount(6)
  await button('分析子目录 媒体').click()
  await expect(results.locator('.entry')).toHaveCount(2)
  await button('上一级').click()
  await expect(results.locator('.entry')).toHaveCount(6)
  await button('定位 ' + movie).click()
  await expect(page.getByRole('textbox', { name: '地址' })).toHaveValue('/' + media)
  await expect(page.locator('.pane .item.chosen')).toContainText('花园.MKV')
  await write('upload', movie, 'file changed', true)
  await page.locator('.taskbar').getByRole('button', { name: '空间分析' }).click()
  await button('定位 ' + movie).click()
  await expect(page.locator('.pane').getByRole('alert')).toContainText('已变化')
  await expect(page.locator('.pane .item.chosen')).toHaveCount(0)
})

test('analyzer switches hosts, marks partial results and clears reports on revocation', async ({ page }) => {
  await page.route('**/api/v1/nodes', async route => {
    const response = await route.fetch()
    const json = await response.json()
    const local = json.nodes[0]
    json.nodes.push({ ...local, id: 'agent+a', hostname: 'NAS', local: false }, { ...local, id: 'agent-b', hostname: 'Offline', status: 'offline', local: false })
    await route.fulfill({ response, json })
  })
  const endpoint = '**/api/v1/files/analyze*'
  const calls: string[] = []
  let status = 200
  await page.route(endpoint, route => {
    const id = new URL(route.request().url()).searchParams.get('node')!
    calls.push(id)
    const total = { size: 243, count: 1 }
    return status === 200 ? route.fulfill({ json: {
      at: 1700000000, visited: 100000, skipped: 2, limit: 'entries', total, direct: total, kinds: { document: total },
      folder_count: 0, folders: [], top: 20, files: [{ path: 'private-' + id + '.txt', size: 243, kind: 'document', modified: 1700000000 }],
    } }) : route.fulfill({ status, body: 'analysis failed' })
  })
  await page.goto('/?view=files&token=browser-admin-token')
  await page.getByRole('region', { name: '桌面快捷方式' }).getByRole('button', { name: '空间分析' }).click()
  const panel = page.getByRole('region', { name: '空间分析', exact: true })
  const host = panel.getByLabel('分析主机')
  const run = panel.getByRole('button', { name: '开始分析' })
  await host.selectOption('agent-b')
  await expect(run).toBeDisabled()
  expect(calls).toHaveLength(0)
  await host.selectOption('agent+a')
  await run.click()
  await expect(panel).toContainText('部分结果')
  await expect(panel).toContainText('跳过 2 项')
  expect(calls).toEqual(['agent+a'])
  const again = panel.getByRole('button', { name: '重新分析' })
  status = 503
  await again.click()
  await expect(panel.getByRole('alert')).toContainText('上次结果')
  await expect(panel).toContainText('private-agent+a.txt')
  status = 403
  await again.click()
  await expect(panel.getByRole('alert')).toContainText('403')
  await expect(panel).not.toContainText('private-agent+a.txt')
  await expect(panel.getByRole('button', { name: '导出 CSV' })).toHaveCount(0)
  status = 200
  await run.click()
  await expect(panel).toContainText('private-agent+a.txt')
  await host.selectOption('agent-b')
  await expect(panel).not.toContainText('private-agent+a.txt')
  await expect(run).toBeDisabled()
})

test('storage shortcut requires opt-in and opens a manual analysis without any automatic scan', async ({ page, request, baseURL }) => {
  const scans: string[] = []
  page.on('request', req => { if (req.url().includes('/files/analyze')) scans.push(req.url()) })
  const recycled = 'report-bin-' + test.info().project.name + '.txt'
  for (const [operation, data] of [['upload', { path: recycled, data: 'c2FtcGxl' }], ['delete', { path: recycled }]] as const) {
    expect((await request.post('/api/v1/files/' + operation, { headers: headers(baseURL!), data })).ok()).toBe(true)
  }
  await plugin(request, baseURL!, false)
  await page.goto('/?view=storage&token=browser-admin-token')
  const storage = page.getByRole('region', { name: '存储管理', exact: true })
  await expect(storage.getByRole('button', { name: '前往插件管理' })).toBeVisible()
  await expect(storage.getByRole('button', { name: '打开空间分析' })).toHaveCount(0)
  await plugin(request, baseURL!, true)
  await page.reload()
  await storage.getByRole('button', { name: '打开空间分析' }).click()
  const panel = page.getByRole('region', { name: '空间分析', exact: true })
  const run = panel.getByRole('button', { name: '开始分析' })
  await expect(run).toBeEnabled()
  expect(scans).toHaveLength(0)
  await run.click()
  await expect(panel.getByRole('button', { name: '重新分析' })).toBeEnabled()
  expect(scans).toHaveLength(1)
  const usage = panel.getByRole('group', { name: '管理根目录空间' })
  await expect(usage).toContainText('管理根目录所在卷')
  await expect(usage).toContainText('历史版本')
  await expect(usage).toContainText('手动备份')
  await expect(panel).not.toContainText(recycled)
  await usage.getByRole('button', { name: '查看回收站' }).click()
  const item = page.locator('.pane .item').filter({ hasText: recycled })
  await item.click()
  await page.locator('.toolbar').getByRole('button', { name: '还原', exact: true }).click()
  await expect(item).toHaveCount(0)
  await page.getByRole('button', { name: '返回监控' }).click()
  await expect(storage).toBeVisible()
})

test('large directory windows jump to a focused batch then browse without stale selections', async ({ page }) => {
  const target = '文件-4021.txt'
  const requested: number[] = []
  await page.route('**/api/v1/files/list?*', async route => {
    const args = route.request().postDataJSON()
    expect(args.window).toBe('1')
    const batch = args.focus === target ? 5 : Number(args.batch)
    requested.push(batch)
    const items = Array.from({ length: batch === 5 ? 50 : 1000 }, (_, i) => ({
      kind: 'file', name: '文件-' + ((batch - 1) * 1000 + i) + '.txt', size: i, modified: 1700000000,
    }))
    await route.fulfill({ json: { items, batch, batches: 5, count: 4050, skipped: 1 } })
  })
  await page.goto('/?view=files&fileNode=local&file=' + encodeURIComponent('media/' + target) + '&token=browser-admin-token')
  const window = page.getByRole('group', { name: '大目录分批浏览' })
  await expect(window).toContainText('跳过 1 项')
  await expect(window.getByLabel('目录批次')).toHaveValue('5')
  await expect(page.locator('.pane .item.chosen')).toContainText(target)
  await window.getByRole('button', { name: '上一批' }).click()
  await expect(window.getByLabel('目录批次')).toHaveValue('4')
  await expect(page.locator('.pane .item.chosen')).toHaveCount(0)
  await page.getByRole('button', { name: '下一页' }).click()
  await expect(page.locator('.pane .item').first()).toContainText('文件-3100.txt')
  await window.getByLabel('目录批次').selectOption('2')
  await expect(page.locator('.pane .item').first()).toContainText('文件-1000.txt')
  expect(requested).toEqual([5, 4, 2])
  expect(await window.evaluate(el => el.scrollWidth <= el.clientWidth + 1)).toBe(true)
})

test('closing the analyzer retires a pending scan without reviving private results', async ({ page }) => {
  let release!: () => void
  const suspended = new Promise<void>(resolve => { release = resolve })
  await page.route('**/api/v1/files/analyze*', async route => {
    await suspended
    const total = { count: 1, size: 10 }
    await route.fulfill({ json: { at: 1700000000, visited: 1, skipped: 0, total, direct: total, kinds: { other: total },
      folder_count: 0, folders: [], top: 20, files: [{ path: 'obsolete.bin', size: 10, modified: 1700000000, kind: 'other' }] } })
  })
  await page.goto('/?view=files&token=browser-admin-token')
  const open = page.getByRole('region', { name: '桌面快捷方式' }).getByRole('button', { name: '空间分析' })
  const panel = page.getByRole('region', { name: '空间分析', exact: true })
  try {
    await open.click()
    const started = page.waitForRequest('**/api/v1/files/analyze*')
    await panel.getByRole('button', { name: '开始分析' }).click()
    await started
    await expect(panel.getByRole('button', { name: '取消分析' })).toBeVisible()
    await page.getByRole('button', { name: '关闭窗口' }).click()
    await expect(panel).toHaveCount(0)
  } finally { release() }
  await open.click()
  await expect(panel.getByRole('button', { name: '开始分析' })).toBeEnabled()
  await expect(panel).not.toContainText('obsolete.bin')
})

test('duplicate checks are explicit, content-based and scoped to the applied filter', async ({ page, request, baseURL }, info) => {
  const folder = 'duplicates-' + info.project.name
  const create = async (path: string, data?: string) => {
    const res = await request.post('/api/v1/files/' + (data ? 'upload' : 'mkdir'), {
      headers: headers(baseURL!), data: { path, data: data && Buffer.from(data).toString('base64') },
    })
    expect(res.status()).toBe(200)
  }
  await create(folder)
  await create(folder + '/旅行备份')
  const backup = folder + '/旅行备份/山景.png'
  await create(backup, 'sample-a')
  await create(folder + '/原始照片.jpg', 'sample-a')
  await create(folder + '/其他照片.jpg', 'sample-b')
  const modes: string[] = []
  page.on('request', req => {
    if (req.url().includes('/api/v1/files/analyze')) modes.push(req.postDataJSON().duplicates ?? 'off')
  })
  await page.goto('/?view=files&fileNode=local&file=' + folder + '/&token=browser-admin-token')
  await page.getByRole('button', { name: '分析此目录' }).click()
  const panel = page.getByRole('region', { name: '空间分析', exact: true })
  const result = panel.getByRole('region', { name: '重复文件', exact: true })
  const click = (name: string) => panel.getByRole('button', { name, exact: true }).click()
  await expect(panel.getByRole('region', { name: '文件榜单' })).toBeVisible()
  await expect(result).toHaveCount(0)
  await click('查找重复文件')
  await expect(result).toContainText('重复逻辑大小 8 B')
  await expect(result).toContainText('已核对 3 个文件')
  await expect(result).not.toContainText('其他照片')
  await expect(result).toContainText(backup)
  await result.scrollIntoViewIfNeeded()
  expect(await panel.evaluate(el => el.scrollWidth <= el.clientWidth + 1)).toBe(true)
  await page.screenshot({ path: info.outputPath('duplicates.png') })
  const event = page.waitForEvent('download')
  await click('导出 CSV')
  const csv = await readFile(await (await event).path(), 'utf8')
  expect(csv).toContain('"重复组 1","' + backup + '"')
  expect(csv).not.toContain('sample-a')
  await click('高级筛选')
  await panel.getByLabel('扩展名').fill('jpg')
  await click('应用筛选')
  await expect(result).toHaveCount(0)
  await click('查找重复文件')
  await expect(result).toContainText('未发现重复文件')
  await click('清除筛选')
  await click('查找重复文件')
  await click('定位重复文件 ' + backup)
  await expect(page.locator('.pane .item.chosen')).toContainText('山景.png')
  expect(modes).toEqual(['off', '1', 'off', '1', 'off', '1'])
})

test('old agents cannot silently turn a duplicate check into a clean result', async ({ page }) => {
  await page.route('**/api/v1/files/analyze*', route => route.fulfill({ json: { total: { count: 0 }, files: [], folders: [] } }))
  await page.goto('/?view=files&token=browser-admin-token')
  await page.getByRole('region', { name: '桌面快捷方式' }).getByRole('button', { name: '空间分析' }).click()
  const panel = page.getByRole('region', { name: '空间分析', exact: true })
  await panel.getByRole('button', { name: '查找重复文件' }).click()
  await expect(panel.getByRole('alert')).toContainText('尚不支持查重')
  await expect(panel).not.toContainText('未发现重复文件')
})

test('malformed duplicate groups do not break the analyzer', async ({ page }) => {
  await page.route('**/api/v1/files/analyze*', route => route.fulfill({ json: {
    total: { count: 2 }, files: [], folders: [], duplicates: { count: 1, groups: [{ count: 2, files: [] }] },
  } }))
  await page.goto('/?view=files&token=browser-admin-token')
  await page.getByRole('region', { name: '桌面快捷方式' }).getByRole('button', { name: '空间分析' }).click()
  const panel = page.getByRole('region', { name: '空间分析', exact: true })
  await panel.getByRole('button', { name: '查找重复文件' }).click()
  await expect(panel.getByRole('alert')).toContainText('分组不完整')
  await expect(panel.getByRole('button', { name: '开始分析' })).toBeEnabled()
})

test('compare two real directory reports and reuse an aggregate baseline after reopening', async ({ page, request, baseURL }, info) => {
  const root = '工作资料-' + info.project.name
  async function write(action: string, path: string, size?: number) {
    const res = await request.post('/api/v1/files/' + action, { headers: headers(baseURL!),
      data: { path, data: size && Buffer.alloc(size, 17).toString('base64') } })
    expect(res.status()).toBe(200)
  }
  const photo = root + '/照片/待整理.jpg'
  await write('mkdir', root)
  await write('mkdir', root + '/照片')
  await write('mkdir', root + '/报告')
  await write('upload', photo, 16384)
  await write('upload', root + '/报告/周报.pdf', 4096)
  const url = '/?view=files&fileNode=local&file=' + encodeURIComponent(root + '/') + '&token=browser-admin-token'
  const panel = page.getByRole('region', { name: '空间分析', exact: true })
  const changes = panel.getByRole('region', { name: '空间变化', exact: true })
  const click = (name: string) => panel.getByRole('button', { name, exact: true }).click()
  async function open() {
    await page.goto(url)
    await page.getByRole('button', { name: '分析此目录' }).click()
    await click('对比空间变化')
  }
  async function download(label: string) {
    const pending = page.waitForEvent('download')
    await click(label)
    return readFile(await (await pending).path(), 'utf8')
  }
  await open()
  await click('设为基准')
  const saved = await download('保存基准文件')
  expect(saved).not.toContain('待整理.jpg')
  expect(JSON.parse(saved).total.size).toBe(20480)
  await write('delete', photo)
  await write('upload', root + '/报告/年度计划.pdf', 49152)
  await click('重新分析')
  await expect(changes).toContainText('净变化 +32 KiB')
  await expect(changes).toContainText('−16 KiB')
  await expect(changes).toContainText('+48 KiB')
  await changes.scrollIntoViewIfNeeded()
  expect(await panel.evaluate(el => el.scrollWidth <= el.clientWidth + 1)).toBe(true)
  await page.screenshot({ path: info.outputPath('changes.png') })
  const csv = await download('导出变化 CSV')
  expect(csv).toContain('"子目录","照片",16384,0,-16384,-1')
  expect(csv).toContain('"子目录","报告",4096,53248,49152,1')
  expect(csv).not.toContain('年度计划.pdf')
  await expect(changes.getByRole('button', { name: '打开变化目录 照片' })).toHaveCount(0)
  await click('打开变化目录 报告')
  await expect(page.getByRole('textbox', { name: '地址' })).toHaveValue('/' + root + '/报告')
  await expect(page.locator('.pane .item').filter({ hasText: '年度计划.pdf' })).toBeVisible()
  await page.locator('.taskbar').getByRole('button', { name: '空间分析' }).click()
  await expect(changes).toContainText('净变化 +32 KiB')
  await click('清除基准')
  await expect(changes).not.toContainText('净变化')
  await page.goto('about:blank')
  await open()
  const input = changes.locator('input[type=file]')
  const upload = (text: string) => input.setInputFiles({ name: 'saved.json', mimeType: 'application/json', buffer: Buffer.from(text) })
  await upload(' '.repeat(65537))
  await expect(changes.getByRole('alert')).toContainText('64 KiB')
  const wrong = JSON.parse(saved)
  wrong.scope.id = 'different'
  await upload(JSON.stringify(wrong))
  await expect(changes.getByRole('alert')).toContainText('不一致')
  await upload(saved)
  await expect(changes).toContainText('净变化 +32 KiB')
  await click('高级筛选')
  await panel.getByLabel('扩展名').fill('pdf')
  await click('应用筛选')
  await expect(panel.getByText(/^当前筛选 · 扩展名 pdf/)).toBeVisible()
  await expect(panel.getByRole('button', { name: '对比空间变化' })).toHaveAttribute('aria-expanded', 'false')
  await expect(panel).not.toContainText('基准 ·')
})

test('partial scans block comparison, recovered reports reuse the baseline and access denial clears it', async ({ page }) => {
  let state = 'ok'
  await page.route('**/api/v1/files/analyze*', route => {
    if (state === 'denied') return route.fulfill({ status: 403, body: 'denied' })
    const total = { count: 1, size: state === 'ok' ? 123 : 45 }
    return route.fulfill({ json: { at: 1700000000, total, direct: total, folders: [], files: [], kinds: { other: total },
      skipped: 0, folder_count: 0, top: 20, visited: 1, limit: state === 'partial' ? 'time' : '',
      retained: { trash: state === 'ok' ? 10 : 128, versions: 12, backups: 8 } } })
  })
  await page.goto('/?view=files&token=browser-admin-token')
  await page.getByRole('region', { name: '桌面快捷方式' }).getByRole('button', { name: '空间分析' }).click()
  const panel = page.getByRole('region', { name: '空间分析', exact: true })
  const changes = panel.getByRole('region', { name: '空间变化', exact: true })
  const click = (name: string) => panel.getByRole('button', { name, exact: true }).click()
  await click('开始分析')
  await click('对比空间变化')
  await click('设为基准')
  state = 'partial'
  await click('重新分析')
  await expect(changes).toContainText('统计不完整')
  await expect(changes).not.toContainText('净变化')
  state = 'complete'
  await click('重新分析')
  await expect(changes).toContainText('净变化 −78 B')
  await expect(changes).toContainText('+118 B')
  if (test.info().project.name === 'mobile') {
    const list = changes.getByRole('list', { name: '占用变化明细' })
    expect(await list.evaluate(el => el.scrollHeight <= el.clientHeight + 1)).toBe(true)
  }
  state = 'denied'
  await click('重新分析')
  await expect(changes).toHaveCount(0)
  state = 'complete'
  await click('开始分析')
  await expect(changes).toContainText('查看两次分析')
})
