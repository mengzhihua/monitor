import { expect, test } from '@playwright/test'
import { readFile } from 'node:fs/promises'
import { openTools } from './mobile-navigation'

test.beforeEach(async ({ request, baseURL }) => {
  for (const token of ['browser-admin-token', 'browser-admin-b-token']) {
    const response = await request.post('/api/v1/plugins/cloud-desktop', {
      headers: { Authorization: 'Bearer ' + token, Origin: baseURL! }, data: { enabled: true },
    })
    expect(response.status()).toBe(200)
  }
})

test('registered host workspace opens from monitoring and handles real files', async ({ page }, info) => {
  await page.goto('/?view=charts&token=browser-admin-token')
  await openTools(page)
  await page.getByTitle('主机文件管理').click()
  const shortcuts = page.getByRole('region', { name: '桌面快捷方式' })
  await expect(shortcuts).toBeVisible()
  await page.screenshot({ path: info.outputPath('desktop.png') })
  await shortcuts.getByRole('button', { name: '主机信息' }).click()
  await expect(page.locator('.host-info')).toContainText('browser-test')
  if (info.project.name === 'desktop') {
    await page.getByRole('button', { name: '还原窗口' }).click()
    const titlebar = page.locator('.titlebar h2')
    const bounds = (await titlebar.boundingBox())!
    await page.mouse.move(bounds.x+35, bounds.y+10)
    await page.mouse.down()
    await page.mouse.move(bounds.x+65, bounds.y+33)
    await page.mouse.up()
    expect((await titlebar.boundingBox())!.x).toBeGreaterThan(bounds.x)
    await page.getByRole('button', { name: '最大化窗口' }).click()
  }
  await page.getByRole('button', {name:'最小化窗口'}).click()
  await shortcuts.getByRole('button', {name:'我的电脑'}).click()
  await expect(page.getByRole('heading', { name: '我的电脑' })).toBeVisible()
  const host = page.locator('.item.host').filter({ hasText: 'browser-test' })
  const search = page.getByRole('textbox', { name: '搜索' })
  await search.fill('没有这台主机')
  await expect(host).toHaveCount(0)
  await page.getByRole('button', { name: '关闭窗口' }).click()
  await shortcuts.getByRole('button', { name: '我的电脑' }).click()
  await expect(search).toHaveValue('')
  await host.click()
  await page.getByRole('button', { name: '新建文件夹' }).click()
  const directory = info.project.name + '-files'
  await page.getByRole('textbox', { name: '名称' }).fill(directory)
  await page.getByRole('button', { name: '确定', exact: true }).click()
  await page.locator('.item').filter({ hasText: directory }).click()
  await page.getByRole('button', { name: '打开 ' + directory }).click()
  await expect(page.getByRole('button', { name: '上传', exact: true })).toBeEnabled()
  await page.getByRole('button', {name:'最小化窗口'}).click()
  await shortcuts.getByRole('button', {name:'最近位置'}).click()
  await page.getByRole('button', {name:new RegExp(directory)}).click()
  await expect(page.getByRole('heading', {name:directory})).toBeVisible()
  await page.getByRole('button', {name:'最小化窗口'}).click()
  await page.locator('.taskbar').getByRole('button', {name:'文件管理'}).click()
  await expect(page.getByRole('heading', {name:directory})).toBeVisible()
  await expect(page.getByRole('button', { name: '上传', exact: true })).toBeEnabled()
  const input = page.locator('.explorer input[type=file]')
  await input.setInputFiles({ name: 'notes.txt', mimeType: 'text/plain', buffer: Buffer.from('主机文件内容') })
  const note = page.locator('.item').filter({ hasText: 'notes.txt' })
  await note.click()
  await page.getByRole('button', { name: '打开 notes.txt' }).click()
  await expect(page.locator('dialog pre')).toHaveText('主机文件内容')
  await page.getByRole('button', { name: '关闭', exact: true }).click()
  await page.getByRole('button', { name: '重命名' }).click()
  await page.getByRole('textbox', { name: '名称' }).fill('renamed.txt')
  await page.getByRole('button', { name: '确定', exact: true }).click()
  await expect(page.locator('.item').filter({ hasText: 'renamed.txt' })).toBeVisible()
  const buffer = Buffer.alloc(700000, 123)
  await input.setInputFiles({ name: 'sample.bin', mimeType: 'application/octet-stream', buffer })
  await page.locator('.item').filter({ hasText: 'sample.bin' }).click()
  const download = page.waitForEvent('download')
  await page.getByRole('button', { name: '下载', exact: true }).click()
  expect(buffer.equals(await readFile((await (await download).path())!))).toBe(true)
  await page.getByRole('button', { name: '列表视图' }).click()
  await page.getByRole('button', { name: '详情', exact: true }).click()
  await page.screenshot({path:info.outputPath('host-files.png')})
  await page.getByRole('button', { name: '删除', exact: true }).click()
  await page.getByRole('button', { name: '确认删除' }).click()
  await expect(page.locator('.item').filter({ hasText: 'sample.bin' })).toHaveCount(0)
  await page.getByRole('button', { name: '返回监控' }).filter({visible:true}).click()
  await expect(page.locator('.metrics-workspace')).toBeVisible()
})

test('a double click or double tap opens a folder when selection reveals toolbar actions', async ({ page, request, baseURL, hasTouch }, info) => {
  const folder = 'open-by-double-' + info.project.name
  const headers = { Authorization: 'Bearer browser-admin-token', Origin: baseURL! }
  for (const path of [folder, folder + '/target']) {
    expect((await request.post('/api/v1/files/mkdir', { headers, data: { path } })).ok()).toBe(true)
  }
  await page.goto('/?view=files&fileNode=local&file=' + folder + '/&token=browser-admin-token')
  await page.getByRole('button', { name: '列表视图' }).click()
  const target = page.locator('.pane .item').filter({ hasText: 'target' })
  await expect(target).toBeVisible()
  if (hasTouch) {
    const bounds = (await target.boundingBox())!
    const x = bounds.x + bounds.width / 2
    const y = bounds.y + bounds.height / 2
    await page.touchscreen.tap(x, y)
    await page.touchscreen.tap(x, y)
  } else {
    await target.dblclick()
  }
  await expect(page.getByRole('textbox', { name: '地址' })).toHaveValue('/' + folder + '/target')
})

test('selection keeps the same file under the pointer across toolbar breakpoints', async ({ page, request, baseURL, hasTouch }, info) => {
  const folder = 'toolbar-' + info.project.name
  const headers = { Authorization: 'Bearer browser-admin-token', Origin: baseURL! }
  for (const path of [folder, folder + '/target']) {
    expect((await request.post('/api/v1/files/mkdir', { headers, data: { path } })).ok()).toBe(true)
  }
  await page.goto('/?view=files&fileNode=local&file=' + folder + '/&token=browser-admin-token')
  const target = page.locator('.pane .item').filter({ hasText: 'target' })
  await expect(target).toBeVisible()
  const check = target.getByRole('checkbox')
  const widths = hasTouch ? [320, 390, 720] : [760, 1024, 1280, 1440, 1680]
  for (const [index, width] of widths.entries()) {
    await page.setViewportSize({ width, height: 800 })
    await page.getByRole('button', { name: index % 2 ? '图标视图' : '列表视图' }).click()
    const before = await target.boundingBox()
    await check.click()
    await expect(page.locator('.toolbar .download-action')).toBeEnabled()
    expect(await target.boundingBox(), 'width ' + width).toEqual(before)
    await check.click()
    await expect(target).toHaveAttribute('aria-pressed', 'false')
  }
  if (hasTouch) {
    await page.setViewportSize({ width: 690, height: 360 })
    await page.getByRole('button', { name: '列表视图' }).click()
    await target.click()
    await expect(target).toBeInViewport({ ratio: 0.7 })
    await expect(page.locator('.pane')).toBeInViewport({ ratio: 0.9 })
    const address = page.getByRole('textbox', { name: '地址' })
    await address.click()
    await expect(address).toBeInViewport({ ratio: 0.9 })
  }
})

test('batch operations and shared locations use the visible directory and selection', async ({ page }, info) => {
  await page.goto('/?view=files&fileNode=local&file=/&token=browser-admin-token')
  const pane = page.locator('.pane')
  const toolbar = page.locator('.toolbar')
  const tool = (name: string) => toolbar.getByRole('button', { name, exact: true })
  const item = (name: string) => pane.locator('.item').filter({ hasText: name })
  const folder = 'batch-' + info.project.name
  await tool('新建文件夹').click()
  await page.getByRole('textbox', { name: '名称' }).fill(folder)
  await page.getByRole('button', { name: '确定', exact: true }).click()
  await item(folder).dblclick()
  await expect(tool('上传')).toBeEnabled()
  let lists = 0
  page.on('request', request => { if (new URL(request.url()).pathname === '/api/v1/files/list') lists++ })
  await page.locator('input[type=file]').setInputFiles(['keep.txt', 'remove.txt'].map(name => ({
    name, mimeType: 'text/plain', buffer: Buffer.from(name),
  })))
  await expect(item('remove.txt')).toBeVisible()
  expect(lists).toBe(1)
  await tool('全选').click()
  await page.getByRole('textbox', {name:'搜索'}).fill('remove')
  await tool('删除').click()
  await expect(page.locator('.prompt')).toContainText('remove.txt')
  await page.getByRole('button', { name:'确认删除' }).click()
  await expect(item('remove.txt')).toHaveCount(0)
  await page.getByRole('textbox', {name:'搜索'}).fill('')
  await item('keep.txt').click({ button: 'right' })
  const menu = pane.locator('.menu')
  const create = menu.getByRole('button', { name: '新建与上传' })
  await expect(menu.getByRole('button', { name: '新建文件夹' })).toBeHidden()
  await create.press('ArrowRight')
  await expect(menu.getByRole('button', { name: '新建文件夹' })).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(create).toBeFocused()
  await menu.getByRole('button', { name: '更多操作' }).click()
  await expect(menu.getByRole('button', { name: '属性' })).toBeVisible()
  await menu.getByRole('button', { name: '返回上一级' }).click()
  await pane.locator('.menu').getByRole('button', {name:'重命名'}).click()
  await page.getByRole('textbox', {name:'名称'}).fill('shared..draft.txt')
  await page.getByRole('button', { name:'确定',exact:true }).click()
  await item('shared..draft.txt').click()
  await tool('分享').click()
  const url = await page.getByLabel('分享链接').inputValue()
  expect(new URL(url).searchParams.has('token')).toBe(false)
  await page.goto(url)
  await expect(item('shared..draft.txt')).toHaveAttribute('aria-pressed','true')
  await tool('压缩').click()
  await item('.zip').click({button:'right'})
  await pane.locator('.menu').getByRole('button',{name:'解压'}).click()
  await expect(pane.locator('.folder')).toHaveCount(1)
  await tool('分享').click()
  const directoryURL = await page.getByLabel('分享链接').inputValue()
  await page.goto(directoryURL)
  await expect(pane.getByRole('heading', {name:folder})).toBeVisible()
  await expect(item('shared..draft.txt')).toBeVisible()
  await item('shared..draft.txt').click()
  await tool('复制').click()
  await tool('粘贴').click()
  const duplicate = item('shared..draft 副本.txt')
  await duplicate.click()
  await tool('剪切').click()
  const extracted = pane.locator('.item').filter({has:page.locator('.folder')})
  await extracted.dblclick()
  await tool('粘贴').click()
  await expect(duplicate).toBeVisible()
  await tool('上级').click()
  await expect(item('shared..draft.txt')).toBeVisible()
  await expect(duplicate).toHaveCount(0)
})


test('address resolves relative paths and preserves forward history at the same location', async ({ page, request, baseURL }, info) => {
  const folder = '地址导航-' + info.project.name
  for (const path of [folder, folder + '/一层', folder + '/同级 目录']) {
    const response = await request.post('/api/v1/files/mkdir?node=', {
      headers: { Authorization: 'Bearer browser-admin-token', Origin: baseURL! }, data: { path },
    })
    expect(response.ok()).toBe(true)
  }
  await page.goto('/?view=files&fileNode=local&file=/&token=browser-admin-token')
  const address = page.getByRole('textbox', { name: '地址' })
  async function enter(value: string, expected: string) {
    await address.fill(value)
    await address.press('Enter')
    await expect(address).toHaveValue(expected)
    await expect(page.getByRole('button', { name: '上传', exact: true })).toBeEnabled()
  }
  await enter('/' + folder + '/一层', '/' + folder + '/一层')
  await enter('../同级 目录', '/' + folder + '/同级 目录')
  await page.getByRole('button', { name: '后退' }).click()
  await enter('./', '/' + folder + '/一层')
  await page.getByRole('button', { name: '前进' }).click()
  await expect(address).toHaveValue('/' + folder + '/同级 目录')
  await enter('../../../../', '/')
  await expect(page.locator('.pane .item').filter({ hasText: folder })).toBeVisible()
})

test('leaving a host directory cancels remaining queued uploads', async ({page}) => {
  await page.goto('/?view=files&fileNode=local&file=/&token=browser-admin-token')
  const upload = page.getByRole('button', {name:'上传',exact:true})
  await expect(upload).toBeEnabled()
  let release!: () => void
  const pause = new Promise<void>(resolve => { release = resolve })
  const received: string[] = []
  await page.route('**/api/v1/files/upload?*', async route => {
    received.push(route.request().postDataJSON().path)
    await pause
    await route.fulfill({json:null})
  })
  try {
    await page.locator('input[type=file]').setInputFiles(['first.txt','second.txt'].map(name => ({
      name, mimeType:'text/plain',buffer:Buffer.from(name),
    })))
    await expect.poll(() => received.length).toBe(1)
    await page.getByRole('navigation', {name:'文件路径'}).getByRole('button',{name:'我的电脑'}).click()
    await page.locator('.item.host').filter({hasText:'browser-test'}).click()
    await expect(upload).toBeEnabled()
  } finally { release() }
  await page.unrouteAll({behavior:'wait'})
  expect(received).toEqual(['first.txt'])
  await expect(page.locator('.pane .item').filter({hasText:'second.txt'})).toHaveCount(0)
})

test('partial copy resumes per destination and keeps the original clipboard', async ({ page, request, baseURL }, info) => {
  const folder = 'copy-retry-' + info.project.name
  const headers = { Authorization: 'Bearer browser-admin-token', Origin: baseURL! }
  for (const path of [folder, folder + '/first', folder + '/second']) {
    expect((await request.post('/api/v1/files/mkdir', { headers, data: { path } })).ok()).toBe(true)
  }
  for (const name of ['a.txt', 'b.txt']) {
    expect((await request.post('/api/v1/files/upload', {
      headers, data: { path: folder + '/' + name, data: Buffer.from(name).toString('base64') },
    })).ok()).toBe(true)
  }
  await page.goto('/?view=files&fileNode=local&file=' + folder + '/&token=browser-admin-token')
  const items = page.locator('.pane .item')
  const tool = (name: string) => page.locator('.toolbar').getByRole('button', { name, exact: true })
  const item = (name: string) => items.filter({ hasText: name })
  async function openDestination(name: string) {
    await item(name).click()
    await page.getByRole('button', { name: '打开 ' + name, exact: true }).click()
    await expect(page.getByRole('textbox', { name: '地址' })).toHaveValue('/' + folder + '/' + name)
  }
  await page.getByRole('button', { name: '列表视图' }).click()
  for (const name of ['a.txt', 'b.txt']) await item(name).getByRole('checkbox').click()
  await tool('复制').click()
  await openDestination('first')
  const endpoint = '**/api/v1/files/copy?*'
  await page.route(endpoint, route => route.request().postDataJSON().path.endsWith('/b.txt')
    ? route.fulfill({ status: 503, body: 'test interruption' }) : route.continue())
  await tool('粘贴').click()
  await expect(page.locator('.pane [role=alert]')).toContainText('已完成 1/2')
  await expect(item('a.txt')).toBeVisible()
  await page.unroute(endpoint)
  await tool('上级').click()
  await openDestination('second')
  await tool('粘贴').click()
  await expect(items).toHaveCount(2)
  await expect(item('a.txt')).toBeVisible()
  await expect(item('b.txt')).toBeVisible()
  await tool('上级').click()
  await openDestination('first')
  await tool('粘贴').click()
  await expect(item('b.txt')).toBeVisible()
  await expect(items).toHaveCount(2)
  await tool('粘贴').click()
  await expect(items).toHaveCount(4)
  await expect(item('a 副本.txt')).toBeVisible()
  await expect(item('b 副本.txt')).toBeVisible()
})

test('partial deletion reselects remaining targets and requires a fresh confirmation', async ({ page, request, baseURL }, info) => {
  const folder = 'delete-retry-' + info.project.name
  const headers = { Authorization: 'Bearer browser-admin-token', Origin: baseURL! }
  async function fileAction(action: string, path: string) {
    const response = await request.post('/api/v1/files/' + action, {
      headers, data: action === 'upload' ? { path, data: '' } : { path },
    })
    expect(response.ok()).toBe(true)
  }
  for (const dir of [folder, folder + '/a', folder + '/b']) await fileAction('mkdir', dir)
  for (const file of ['b/child.txt', 'c.txt', 'keep.txt']) await fileAction('upload', folder + '/' + file)
  await page.goto('/?view=files&fileNode=local&file=' + folder + '/&token=browser-admin-token')
  await page.getByRole('button', { name: '列表视图' }).click()
  const check = (name: string) => page.getByRole('checkbox', { name: '选择 ' + name, exact: true })
  for (const name of ['a', 'b', 'c.txt']) await check(name).click()
  const remove = page.locator('.toolbar').getByRole('button', { name: '删除', exact: true })
  const confirm = page.getByRole('button', { name: '确认删除' })
  await remove.click()
  await expect(page.locator('.prompt')).toContainText('移到回收站')
  await confirm.click()
  await expect(check('a')).toHaveCount(0)
  await expect(check('b')).toHaveCount(0)
  await expect(check('c.txt')).toHaveCount(0)
  await expect(check('keep.txt')).toBeVisible()
  await page.locator('.toolbar').getByRole('button', { name: '回收站', exact: true }).click()
  await expect(page.getByRole('heading', { name: '回收站' })).toBeVisible()
  await expect(page.locator('.pane .item').filter({ hasText: folder + '/b' })).toBeVisible()
  await page.locator('.pane .item').filter({ hasText: folder + '/b' }).click()
  await page.locator('.toolbar').getByRole('button', { name: '还原', exact: true }).click()
  await page.goto('/?view=files&fileNode=local&file=' + folder + '/&token=browser-admin-token')
  await expect(check('b')).toBeVisible()
  await expect(check('keep.txt')).toBeVisible()
})

test('a partial move shows completed files and retries only the remaining selection', async ({ page, request, baseURL }, info) => {
  const folder = 'move-retry-' + info.project.name
  const seed = async (action: string, path: string, data?: string) => {
    const response = await request.post('/api/v1/files/' + action, {
      headers: { Authorization: 'Bearer browser-admin-token', Origin: baseURL! },
      data: { path, data },
    })
    expect(response.ok()).toBe(true)
  }
  await seed('mkdir', folder)
  await seed('mkdir', folder + '/dest')
  for (const path of ['a.txt', 'b.txt', 'dest/b.txt']) {
    await seed('upload', folder + '/' + path, Buffer.from(path).toString('base64'))
  }
  await page.goto('/?view=files&fileNode=local&file=' + folder + '/&token=browser-admin-token')
  const tool = (name: string) => page.locator('.toolbar').getByRole('button', { name, exact: true })
  const item = (name: string) => page.locator('.pane .item').filter({ hasText: name })
  await page.getByRole('button', { name: '列表视图' }).click()
  await item('a.txt').getByRole('checkbox').click()
  await item('b.txt').getByRole('checkbox').click()
  await expect(page.locator('.pane .item[aria-pressed=true]')).toHaveCount(2)
  await tool('剪切').click()
  await item('dest').dblclick()
  await tool('粘贴').click()
  await expect(page.locator('.pane [role=alert]')).toContainText('剪切未完成')
  await expect(item('a.txt')).toHaveCount(0)
  await expect(item('b.txt')).toBeVisible()
  await tool('上级').click()
  await expect(item('a.txt')).toBeVisible()
  await expect(item('b.txt')).toBeVisible()
  await item('dest').dblclick()
  await expect(page.getByRole('textbox', { name: '地址' })).toHaveValue('/' + folder + '/dest')
  await item('b.txt').click()
  await tool('重命名').click()
  await page.getByRole('textbox', { name: '名称' }).fill('original.txt')
  await page.getByRole('button', { name: '确定', exact: true }).click()
  await expect(item('original.txt')).toBeVisible()
  await tool('粘贴').click()
  await expect(item('a.txt')).toBeVisible()
  await expect(item('b.txt')).toBeVisible()
  await expect(tool('粘贴')).toHaveCount(0)
  for (const [name, content] of [['a.txt', 'a.txt'], ['b.txt', 'b.txt'], ['original.txt', 'dest/b.txt']] as const) {
    const response = await request.post('/api/v1/files/read', {
      headers: { Authorization: 'Bearer browser-admin-token', Origin: baseURL! },
      data: { path: folder + '/dest/' + name },
    })
    expect(response.ok()).toBe(true)
    expect(Buffer.from(await response.json(), 'base64').toString()).toBe(content)
  }
  await tool('上级').click()
  await expect(item('dest')).toBeVisible()
  await expect(page.locator('.pane .item')).toHaveCount(1)
})

test('type filters distinguish directories from files and survive a refresh', async ({ page, request, baseURL }, info) => {
  const root = '类型-' + info.project.name
  const headers = { Authorization: 'Bearer browser-admin-token', Origin: baseURL! }
  for (const path of [root, root + '/备份.zip']) {
    expect((await request.post('/api/v1/files/mkdir', { headers, data: { path } })).ok()).toBe(true)
  }
  for (const name of ['资料.ZIP', 'zip']) {
    expect((await request.post('/api/v1/files/upload', { headers, data: { path: root + '/' + name, data: '' } })).ok()).toBe(true)
  }
  await page.goto('/?view=files&fileNode=local&file=' + root + '/&token=browser-admin-token')
  const button = (name: string) => page.getByRole('button', { name, exact: true })
  const items = page.locator('.pane .item')
  await button('压缩包').click()
  await expect(items).toHaveCount(1)
  await expect(items).toContainText('资料.ZIP')
  await button('刷新').click()
  await expect(items).toHaveCount(1)
  await expect(button('压缩包')).toHaveAttribute('aria-pressed', 'true')
  await button('全选').click()
  await expect(button('解压')).toBeVisible()
  await button('删除').click()
  await expect(page.locator('.prompt')).toContainText('将「资料.ZIP」移到回收站？')
  await button('取消').click()
  await button('图片').click()
  await expect(page.locator('.pane .empty')).toHaveText('没有匹配项')
  await button('文件夹').click()
  await items.click({ button: 'right' })
  await expect(button('解压')).toHaveCount(0)
  await page.locator('.pane .menu').getByRole('button', { name: '打开', exact: true }).click()
  await expect(button('全部')).toHaveAttribute('aria-pressed', 'true')
  await expect(page.locator('.pane .empty')).toContainText('此文件夹为空')
})

test('type sorting agrees across views and changing sort starts on the first page', async ({ page, isMobile }) => {
  const files = [
    { name: 'Z-folder', kind: 'folder', size: 0, modified: 0 },
    { name: 'A10.txt', kind: 'file', size: 30, modified: 4 },
    { name: 'A2.TXT', kind: 'file', size: 10, modified: 6 },
    { name: 'B.pdf', kind: 'file', size: 20, modified: 5 },
    ...Array.from({ length: 98 }, (_, i) => ({ name: 'Z' + i + '.zip', kind: 'file', size: 1, modified: 1 })),
  ]
  await page.route('**/api/v1/files/list?*', route => route.fulfill({ json: files }))
  await page.goto('/?view=files&fileNode=local&file=/&token=browser-admin-token')
  const sort = page.getByRole('combobox', { name: '排序' })
  const button = (name: string) => page.getByRole('button', { name, exact: true })
  const names = page.locator('.pane .item .namecell > span:last-child')
  await button('下一页').click()
  await button('列表视图').click()
  const typeHeader = page.locator('.cols').getByRole('button', { name: /^类型/ })
  if (isMobile) await sort.selectOption('kind')
  else await typeHeader.click()
  await expect(sort).toHaveValue('kind')
  await expect(button('上一页')).toBeDisabled()
  await expect(names.nth(0)).toHaveText('Z-folder')
  await expect(names.nth(1)).toHaveText('B.pdf')
  await expect(names.nth(2)).toHaveText('A2.TXT')
  await expect(names.nth(3)).toHaveText('A10.txt')
  const direction = page.getByRole('button', { name: /^切换排序方向/ })
  await direction.click()
  await button('图标视图').click()
  await expect(direction).toContainText('降序')
  await expect(names.nth(0)).toHaveText('Z-folder')
  await expect(names.nth(1)).toHaveText('Z97.zip')
  await sort.selectOption('size')
  await expect(names.nth(1)).toHaveText('A10.txt')
  await direction.click()
  await expect(names.nth(1)).toHaveText('Z97.zip')
  await sort.selectOption('time')
  await expect(direction).toContainText('降序')
  await expect(names.nth(1)).toHaveText('A2.TXT')
  await sort.selectOption('kind')
  await expect(direction).toContainText('升序')
  await expect(names.nth(1)).toHaveText('B.pdf')
})

test('directory history restores filters and clamps the page against the latest listing', async ({ page }) => {
  const folders = Array.from({ length: 102 }, (_, i) => ({
    name: '目录-' + (i + 1), kind: 'folder', size: 0, modified: 0,
  }))
  const parent = '父目录'
  const reads: string[] = []
  let failNext = false
  await page.route('**/api/v1/files/list?*', route => {
    const path = route.request().postDataJSON().path
    reads.push(path)
    if (failNext) {
      failNext = false
      return route.fulfill({ status: 503, body: '暂时无法读取' })
    }
    return route.fulfill({ json: path === parent ? folders : [] })
  })
  await page.goto('/?' + new URLSearchParams({ view: 'files', fileNode: 'local', file: parent + '/', token: 'browser-admin-token' }))
  const button = (name: string) => page.getByRole('button', { name, exact: true })
  const search = page.getByRole('textbox', { name: '搜索' })
  const last = page.locator('.pane .item').filter({ hasText: '目录-102' })
  await expect(page.locator('.pane .item')).toHaveCount(100)
  await search.fill('目录')
  await button('文件夹').click()
  await button('下一页').click()
  await last.click()
  await button('打开 目录-102').click()
  await expect(search).toHaveValue('')
  await search.fill('子目录')
  await button('后退').click()
  await expect(search).toHaveValue('目录')
  await expect(button('文件夹')).toHaveAttribute('aria-pressed', 'true')
  await expect(last).toBeVisible()
  await expect(last).toHaveAttribute('aria-pressed', 'false')
  await last.click()
  const before = reads.length
  const crumbs = page.getByRole('navigation', { name: '文件路径' })
  await crumbs.getByRole('button', { name: parent, exact: true }).click()
  await expect(search).toHaveValue('目录')
  await expect(button('文件夹')).toHaveAttribute('aria-pressed', 'true')
  await expect(last).toHaveAttribute('aria-pressed', 'true')
  await expect(button('前进')).toBeEnabled()
  await button('前进').click()
  await expect(search).toHaveValue('子目录')
  await expect(button('上传')).toBeEnabled()
  expect(reads.slice(before)).toEqual([parent + '/目录-102'])
  await button('上级').click()
  await expect(last).toBeVisible()
  failNext = true
  await button('刷新').click()
  await button('重新读取').click()
  await expect(last).toBeVisible()
  folders.splice(1)
  await button('刷新').click()
  await expect(page.locator('.pane .item')).toHaveText(/目录-1/)
  await expect(button('上一页')).toHaveCount(0)
  await crumbs.getByRole('button', { name: 'browser-test', exact: true }).click()
  await expect(page.getByRole('textbox', { name: '地址' })).toHaveValue('/')
  await expect(page.locator('.pane .empty')).toContainText('此文件夹为空')
  expect(reads.at(-1)).toBe('.')
})

test('paginated file selection keeps its range anchor and deletes only confirmed matches', async ({ page, request, baseURL }, info) => {
  const folder = 'pages-' + info.project.name
  const headers = { Authorization: 'Bearer browser-admin-token', Origin: baseURL! }
  const name = (i: number) => '条目-' + String(i).padStart(3, '0') + '.txt'
  const names = Array.from({ length: 105 }, (_, i) => name(i + 1))
  expect((await request.post('/api/v1/files/mkdir', { headers, data: { path: folder } })).ok()).toBe(true)
  for (const file of names) {
    const response = await request.post('/api/v1/files/upload', { headers, data: { path: folder + '/' + file, data: '' } })
    expect(response.ok()).toBe(true)
  }
  await page.goto('/?view=files&fileNode=local&file=' + folder + '/&token=browser-admin-token')
  const item = (i: number) => page.locator('.pane .item').filter({ hasText: name(i) })
  const button = (label: string) => page.getByRole('button', { name: label, exact: true })
  const footer = page.locator('.browser footer')
  await item(99).click()
  await button('下一页').click()
  await item(102).click({ modifiers: ['Shift'] })
  await expect(footer).toContainText('已选 4 项')
  await item(101).click({ modifiers: ['Shift'] })
  await expect(footer).toContainText('已选 3 项')
  await button('删除').click()
  const prompt = page.locator('.prompt')
  await expect(prompt.getByRole('listitem')).toHaveText([name(99), name(100), name(101)])
  await button('取消').click()
  await button('全选本页').click()
  await expect(footer).toContainText('已选 7 项')
  await button('清除选择').click()
  await expect(footer).not.toContainText('已选')
  await item(103).click()
  await button('上一页').click()
  await item(99).click({ modifiers: ['Shift'] })
  await expect(footer).toContainText('已选 5 项')
  await item(100).click({ modifiers: ['Shift'] })
  await expect(footer).toContainText('已选 4 项')
  await item(99).click()
  await button('下一页').click()
  await item(101).click({ modifiers: ['Shift'] })
  await page.getByRole('textbox', { name: '搜索' }).fill('条目-10')
  await button('删除').click()
  await expect(prompt.getByRole('listitem')).toHaveText([name(100), name(101)])
  await button('确认删除').click()
  await expect(footer).toContainText('4 个项目')
  const list = await request.post('/api/v1/files/list', { headers, data: { path: folder } })
  expect(list.ok()).toBe(true)
  const remaining = await list.json() as { name: string }[]
  expect(remaining.map(entry => entry.name).sort()).toEqual(names.filter(file => file !== name(100) && file !== name(101)))
})

for (const interruption of ['navigate', 'stop', 'disable'] as const) {
  test(`interrupted chunked upload releases the host slot (${interruption})`, async ({ page, request, baseURL }, info) => {
    await page.goto('/?view=files&fileNode=local&file=/&token=browser-admin-token')
    const upload = page.locator('input[type=file]')
    await expect(upload).toBeEnabled()
    const suffix = interruption + '-' + info.project.name
    const original = 'interrupted-' + suffix + '.bin'
    const retry = 'retry-' + suffix + '.bin'
    const data = Buffer.alloc(700000, 137)
    const file = (name: string) => ({ name, mimeType: 'application/octet-stream', buffer: data })
    const action = interruption === 'navigate' ? 'upload-start' : 'upload-chunk'
    let held = false
    let release!: () => void
    const gate = new Promise<void>(resolve => { release = resolve })
    await page.route('**/api/v1/files/' + action + '?*', async route => {
      if (route.request().postDataJSON().path !== original || held) return route.continue()
      const response = await route.fetch()
      expect(response.ok()).toBe(true)
      held = true
      await gate
      await route.fulfill({ response })
    })
    try {
      await upload.setInputFiles([file(original), file('queued-' + suffix)])
      await expect.poll(() => held).toBe(true)
      if (interruption === 'navigate') {
        await page.getByRole('navigation', { name: '文件路径' }).getByRole('button', { name: '我的电脑' }).click()
        await page.locator('.item.host').filter({ hasText: 'browser-test' }).click()
        await expect(upload).toBeEnabled()
        await upload.setInputFiles(file(retry))
      } else if (interruption === 'disable') {
        const response = await request.post('/api/v1/plugins/cloud-desktop', {
          headers: { Origin: baseURL!, Authorization: 'Bearer browser-admin-token' }, data: { enabled: false },
        })
        expect(response.ok()).toBe(true)
        await expect(page.getByRole('button', { name: '前往插件管理' })).toBeVisible()
        const cancelled = page.waitForResponse(response => response.url().includes('/files/upload-cancel?'))
        release()
        expect((await cancelled).status()).toBe(200)
        await page.goto('/?view=files&fileNode=local&file=/&token=browser-admin-b-token')
        await upload.setInputFiles(file(retry))
      } else {
        await page.getByRole('button', { name: '停止上传', exact: true }).click()
      }
    } finally {
      release()
    }
    if (interruption === 'stop') {
      await expect(upload).toBeEnabled()
      await upload.setInputFiles(file(retry))
    }
    const entry = (name: string) => page.locator('.pane .item').filter({ hasText: name })
    await entry(retry).click()
    await expect(entry(original)).toHaveCount(0)
    await expect(entry('queued-' + suffix)).toHaveCount(0)
    const downloaded = page.waitForEvent('download')
    await page.getByRole('button', { name: '下载', exact: true }).click()
    expect(data.equals(await readFile((await (await downloaded).path())!))).toBe(true)
  })
}

test('stopped and incomplete downloads never publish a partial file and can be retried', async ({ page }, info) => {
  const name = `download-check-${info.project.name}-${info.repeatEachIndex}.bin`
  const bytes = Buffer.alloc(700000, 59)
  await page.goto('/?view=files&fileNode=local&file=/&token=browser-admin-token')
  const upload = page.locator('input[type=file]')
  await expect(upload).toBeEnabled()
  await upload.setInputFiles({ name, mimeType: 'application/octet-stream', buffer: bytes })
  await page.locator('.pane .item').filter({ hasText: name }).click()
  const download = page.locator('.toolbar').getByRole('button', { name: '下载', exact: true })
  const saved: string[] = []
  page.on('download', event => saved.push(event.suggestedFilename()))

  let received = false
  let phase: 'hold' | 'short' | 'pass' = 'hold'
  let release!: () => void
  const gate = new Promise<void>(resolve => { release = resolve })
  await page.route('**/api/v1/files/read-chunk?*', async route => {
    if (route.request().postDataJSON().offset === '0' || phase === 'pass') return route.continue()
    const hold = phase === 'hold'
    const response = await route.fetch()
    if (hold) {
      received = true
      await gate
      await route.fulfill({ response })
    } else {
      const part = await response.json()
      await route.fulfill({ json: { ...part, data: Buffer.from('short').toString('base64') } })
    }
  })
  try {
    await download.click()
    await expect.poll(() => received).toBe(true)
    await page.getByRole('button', { name: '停止下载', exact: true }).click()
    await expect(page.locator('.browser footer')).toContainText('已停止下载')
  } finally {
    release()
  }
  phase = 'short'
  await download.click()
  await expect(page.locator('.pane [role=alert]')).toContainText('文件块长度异常')
  phase = 'pass'
  expect(saved).toEqual([])
  const finished = page.waitForEvent('download')
  await download.click()
  expect(bytes.equals(await readFile((await (await finished).path())!))).toBe(true)
  expect(saved).toEqual([name])
})

test('desktop pins reopen the right directory, persist, and stay private to the account', async ({ page, baseURL, request }, info) => {
  const folder = '桌面目录-' + info.project.name
  const response = await request.post('/api/v1/files/mkdir', {
    headers: { Authorization: 'Bearer browser-admin-token', Origin: baseURL! }, data: { path: folder },
  })
  expect(response.ok()).toBe(true)
  await page.goto('/?view=files&fileNode=local&file=' + encodeURIComponent(folder + '/') + '&token=browser-admin-token')
  await page.getByRole('button', { name: '固定到桌面' }).click()
  await expect(page.getByRole('button', { name: '从桌面移除' })).toHaveAttribute('aria-pressed', 'true')
  await page.goto('/?view=files')
  const pins = page.getByRole('group', { name: '固定位置' })
  const open = pins.getByRole('button', { name: '打开 browser-test / ' + folder })
  await expect(open).toBeVisible()
  await page.screenshot({ path: info.outputPath('pinned-desktop.png') })
  await open.click()
  await expect(page.locator('.pane h2')).toHaveText(folder)
  await page.goto('/?view=files&token=browser-admin-b-token')
  await expect(page.getByRole('region', { name: '桌面快捷方式' })).toBeVisible()
  await expect(pins).toHaveCount(0)
  await page.goto('/?view=files&token=browser-admin-token')
  await pins.getByRole('button', { name: '移除快捷方式 browser-test / ' + folder }).click()
  await page.reload()
  await expect(page.getByRole('region', { name: '桌面快捷方式' })).toBeVisible()
  await expect(pins).toHaveCount(0)
  await page.goto('/?view=files&fileNode=local&file=' + encodeURIComponent(folder + '/'))
  await expect(page.locator('.pane h2')).toHaveText(folder)
  await expect(page.getByRole('button', {name:'固定到桌面'})).toBeEnabled()
})

test('desktop diagnostics run all modes and reload the personal log', async ({ page }, info) => {
  await page.goto('/?view=files&token=browser-admin-token')
  const open = () => page.getByRole('region', { name: '桌面快捷方式' }).getByRole('button', { name: '文件诊断' }).click()
  await open()
  const panel = page.getByRole('region', { name: '文件诊断' })
  for (const [mode, text] of [['connection', '24 字节'], ['directory','根目录可读取'], ['transfer', '49152 字节']]) {
    await panel.getByLabel('诊断模式').selectOption(mode)
    await panel.getByRole('button', { name: '运行诊断' }).click()
    await expect(panel.getByRole('status')).toContainText(text)
    await expect(panel.getByRole('listitem').first()).toContainText(text)
  }
  await page.reload()
  await open()
  await expect(panel.getByRole('listitem').first()).toContainText('48 KiB 传输校验')
  await page.screenshot({ path: info.outputPath('diagnostic-history.png') })
  await page.goto('/?view=files&token=browser-admin-b-token')
  await open()
  await expect(panel).toContainText('暂无诊断记录')
  await panel.getByLabel('日志主机').selectOption('local')
  await panel.getByLabel('仅看失败').check()
  await expect(panel).toContainText('没有符合筛选条件的诊断记录')
})

test('a pending log read allows diagnostics and a newer history filter to finish', async ({ page }) => {
  const logURL = '**/api/v1/files/diagnostic-history*'
  let release!: () => void
  const hold = new Promise<void>(resolve => { release = resolve })
  let delayNext = true
  let held = 0
  await page.route(logURL, async route => {
    if (!delayNext) return route.continue()
    delayNext = false
    // Capture the real snapshot now and delay only its delivery.
    const snapshot = await route.fetch()
    held++
    await hold
    await route.fulfill({ response: snapshot })
  })
  const panel = page.getByRole('region', { name: '文件诊断' })
  try {
    await page.goto('/?view=files&token=browser-admin-token')
    await page.getByRole('region', { name: '桌面快捷方式' }).getByRole('button', { name: '文件诊断' }).click()
    await expect.poll(() => held).toBe(1)
    const run = panel.getByRole('button', { name: '运行诊断' })
    await expect(run).toBeEnabled()
    await run.click()
    await expect(panel.getByRole('status')).toContainText('24 字节')
    await expect(panel.getByRole('listitem').first()).toContainText('连接检查')

    delayNext = true
    await panel.getByRole('button', { name: '刷新日志' }).click()
    await expect.poll(() => held).toBe(2)
    const filtered = page.waitForResponse(response =>
      response.url().includes('/diagnostic-history?failed=1') && response.ok())
    await panel.getByLabel('仅看失败').check()
    await filtered
  } finally {
    release()
    await page.unrouteAll({ behavior: 'wait' })
  }
  await expect(panel.getByLabel('仅看失败')).toBeChecked()
  await expect(panel.getByRole('button', { name: '刷新日志' })).toBeEnabled()
  await expect(panel.getByRole('listitem').filter({ hasText: '通过 ·' })).toHaveCount(0)
  await expect(panel.getByRole('alert')).toHaveCount(0)
})

test('diagnostic history keeps the current list through temporary errors and replaces it on retry', async ({ page }) => {
  await page.goto('/?view=files&token=browser-admin-token')
  await page.getByRole('region', { name: '桌面快捷方式' }).getByRole('button', { name: '文件诊断' }).click()
  const panel = page.getByRole('region', { name: '文件诊断' })
  const refresh = panel.getByRole('button', { name: '刷新日志' })
  const first = panel.getByRole('listitem').first()
  const alert = panel.getByRole('alert')
  await panel.getByRole('button', { name: '运行诊断' }).click()
  await expect(panel.getByRole('status')).toContainText('24 字节')
  await expect(refresh).toBeEnabled()
  await expect(first).toContainText('连接检查')

  let status = 503
  await page.route('**/api/v1/files/diagnostic-history*', route => status
    ? route.fulfill({ status, body: '日志读取失败' })
    : route.continue())
  await panel.getByLabel('诊断模式').selectOption('directory')
  await panel.getByRole('button', { name: '运行诊断' }).click()
  await expect(alert).toContainText('503')
  await expect(first).toContainText('连接检查')
  await expect(alert).toContainText('上次读取')
  await expect(alert).not.toContainText('/api/v1/')
  status = 0
  await refresh.click()
  await expect(first).toContainText('根目录读取')
  await expect(alert).toHaveCount(0)

  status = 403
  await refresh.click()
  await expect(alert).toContainText('403')
  await expect(first).toHaveCount(0)
  status = 0
  await refresh.click()
  await expect(first).toContainText('根目录读取')
  status = 503
  await panel.getByLabel('仅看失败').check()
  await expect(alert).toContainText('503')
  await expect(first).toHaveCount(0)
})

test('changing accounts clears diagnostic history and ignores an earlier account response', async ({ page }) => {
  await page.goto('/?view=files&token=browser-admin-token')
  await page.getByRole('region', { name: '桌面快捷方式' }).getByRole('button', { name: '文件诊断' }).click()
  const panel = page.getByRole('region', { name: '文件诊断' })
  const run = panel.getByRole('button', { name: '运行诊断' })
  await run.click()
  await expect(panel.getByRole('listitem').first()).toContainText('连接检查')
  await expect(panel.getByRole('status')).toContainText('24 字节')

  let release!: () => void
  const hold = new Promise<void>(resolve => { release = resolve })
  const endpoint = '**/api/v1/files/diagnose?*'
  let pending = false
  await page.route(endpoint, async route => {
    if (pending) return route.continue()
    const response = await route.fetch()
    pending = true
    await hold
    await route.fulfill({ response })
  })
  try {
    await run.click()
    await expect.poll(() => pending).toBe(true)
    await page.evaluate(() => {
      const frame = document.createElement('iframe')
      frame.hidden = true
      document.body.appendChild(frame)
      frame.contentWindow!.sessionStorage.setItem('monitor.token', 'browser-admin-b-token')
    })
    await expect(panel.getByRole('listitem')).toHaveCount(0)
    await expect(run).toBeEnabled()
    const read = page.waitForRequest(req => req.url().includes('/files/diagnostic-history') &&
      req.headers().authorization === 'Bearer browser-admin-b-token')
    await panel.getByRole('button', { name: '刷新日志' }).click()
    await read
  } finally {
    release()
    await page.unrouteAll({ behavior: 'wait' })
  }
  await expect(panel.getByRole('status')).toHaveCount(0)
  await expect(run).toBeEnabled()
})

test('a failed folder opens diagnostics at the same host and path', async ({ page }, info) => {
  const path = 'private-missing-' + info.project.name
  await page.goto('/?view=files&fileNode=local&file=/' + path + '/&token=browser-admin-token')
  await page.getByRole('button', { name: '诊断此目录' }).click()
  const panel = page.getByRole('region', { name: '文件诊断' })
  await expect(panel.getByLabel('目标主机').locator('option:checked')).toHaveText('browser-test')
  await expect(panel.getByLabel('诊断模式')).toHaveValue('path')
  await expect(panel.getByLabel('相对路径')).toHaveValue(path)
  const run = panel.getByRole('button', { name: '运行诊断' })
  const endpoint = '**/api/v1/files/diagnose?*'
  let release!: () => void
  const pending = new Promise<void>(resolve => { release = resolve })
  await page.route(endpoint, async route => { await pending; await route.continue() }, { times: 1 })
  try {
    await Promise.all([page.waitForRequest(request => new URL(request.url()).pathname === '/api/v1/files/diagnose'), run.click()])
    await page.getByRole('button', { name: '最小化窗口' }).click()
    await expect(panel).toBeHidden()
    await page.locator('.taskbar').getByRole('button', { name: '文件诊断' }).click()
    await expect(panel.getByRole('button', { name: '诊断中…' })).toBeDisabled()
    await expect(panel.getByLabel('相对路径')).toHaveValue(path)
  } finally { release() }
  await expect(panel.getByRole('status')).toContainText('目录不存在')
  await expect(panel.getByRole('status')).toContainText('HTTP 400')
  await expect(panel.getByRole('status')).not.toContainText('/api/v1/')
  const latest = panel.getByRole('listitem').first()
  await expect(latest).toContainText('指定目录读取 · 目录不存在')
  await expect(latest).not.toContainText(path)
  await panel.getByLabel('相对路径').fill('.')
  await run.click()
  await expect(latest).toContainText('通过')
  await expect(latest).toContainText('根目录可读取')
  const host = panel.getByLabel('日志主机')
  await expect(host).toHaveValue('local')
  const failures = panel.getByLabel('仅看失败')
  await failures.check()
  await expect(latest).toContainText('指定目录读取 · 目录不存在')
  await expect(panel.getByRole('listitem').filter({ hasText: '通过 ·' })).toHaveCount(0)
  await host.selectOption('')
  await expect(latest).toContainText('目录不存在')
  await panel.getByRole('button', { name: '刷新日志' }).click()
  await expect(latest).toContainText('目录不存在')
  await failures.uncheck()
  await expect(latest).toContainText('通过')
  await page.getByRole('button', { name: '关闭窗口' }).click()
  await expect(page.locator('.taskbar').getByRole('button', { name: '文件诊断' })).toHaveCount(0)
  await page.getByRole('region', { name: '桌面快捷方式' }).getByRole('button', { name: '文件诊断' }).click()
  await expect(panel.getByLabel('诊断模式')).toHaveValue('connection')
  await expect(panel.getByRole('status')).toHaveCount(0)
  await expect(panel.getByRole('listitem').first()).toContainText('根目录可读取')
})

test('sharing a folder opens that folder, and cut-paste in place keeps the files', async ({ page, request, baseURL }, info) => {
  const folder = 'share-cut-' + info.project.name
  const headers = { Authorization: 'Bearer browser-admin-token', Origin: baseURL! }
  expect((await request.post('/api/v1/files/mkdir', { headers, data: { path: folder } })).ok()).toBe(true)
  expect((await request.post('/api/v1/files/mkdir', { headers, data: { path: folder + '/nested' } })).ok()).toBe(true)
  expect((await request.post('/api/v1/files/upload', {
    headers, data: { path: folder + '/nested/a..b.txt', data: Buffer.from('dotted').toString('base64') },
  })).ok()).toBe(true)
  await page.goto('/?view=files&fileNode=local&file=' + folder + '/&token=browser-admin-token')
  const item = (name: string) => page.locator('.pane .item').filter({ hasText: name })
  const tool = (name: string) => page.locator('.toolbar').getByRole('button', { name, exact: true })
  await item('nested').click()
  await tool('分享').click()
  const url = await page.getByLabel('分享链接').inputValue()
  expect(new URL(url).searchParams.get('file')?.endsWith('/')).toBe(true)
  await page.goto(url)
  await expect(page.getByRole('heading', { name: 'nested' })).toBeVisible()
  await expect(item('a..b.txt')).toBeVisible()
  await item('a..b.txt').click()
  await tool('剪切').click()
  await tool('粘贴').click()
  await expect(item('a..b.txt')).toBeVisible()
  await expect(page.locator('.pane [role=alert]')).toHaveCount(0)
})

test('deleted folders go to the recycle bin and nested search finds child files', async ({ page, request, baseURL }, info) => {
  const folder = 'nas-gap-' + info.project.name
  const headers = { Authorization: 'Bearer browser-admin-token', Origin: baseURL! }
  for (const path of [folder, folder + '/docs', folder + '/docs/nested']) {
    expect((await request.post('/api/v1/files/mkdir', { headers, data: { path } })).ok()).toBe(true)
  }
  expect((await request.post('/api/v1/files/upload', {
    headers, data: { path: folder + '/docs/nested/deep-report.txt', data: Buffer.from('nested').toString('base64') },
  })).ok()).toBe(true)
  await page.goto('/?view=files&fileNode=local&file=' + folder + '/&token=browser-admin-token')
  const item = (name: string) => page.locator('.pane .item').filter({ hasText: name })
  const tool = (name: string) => page.locator('.toolbar').getByRole('button', { name, exact: true })
  await expect(page.locator('.browser footer')).toContainText('可用')
  await page.getByRole('textbox', { name: '搜索' }).fill('deep-report')
  await page.getByRole('button', { name: '当前目录' }).click()
  await expect(item('docs/nested/deep-report.txt')).toBeVisible()
  await item('docs/nested/deep-report.txt').click()
  const saved = page.waitForEvent('download')
  await tool('下载').click()
  expect((await saved).suggestedFilename()).toBe('deep-report.txt')
  await page.getByRole('button', { name: '搜索子目录' }).click()
  await page.getByRole('textbox', { name: '搜索' }).fill('')
  await item('docs').click()
  await tool('删除').click()
  await page.getByRole('button', { name: '确认删除' }).click()
  await expect(item('docs')).toHaveCount(0)
  await page.locator('.toolbar').getByRole('button', { name: '回收站', exact: true }).click()
  await expect(page.getByRole('heading', { name: '回收站' })).toBeVisible()
  await expect(item(folder + '/docs')).toBeVisible()
  await item(folder + '/docs').click()
  await tool('还原').click()
  await page.goto('/?view=files&fileNode=local&file=' + folder + '/&token=browser-admin-token')
  await expect(item('docs')).toBeVisible()
})

test('chmod, favorites, overwrite versions, and PDF preview work in the file manager', async ({ page, request, baseURL }, info) => {
  const folder = 'nas-station-' + info.project.name
  const headers = { Authorization: 'Bearer browser-admin-token', Origin: baseURL! }
  expect((await request.post('/api/v1/files/mkdir', { headers, data: { path: folder } })).ok()).toBe(true)
  expect((await request.post('/api/v1/files/upload', {
    headers, data: { path: folder + '/note.txt', data: Buffer.from('old').toString('base64') },
  })).ok()).toBe(true)
  const pdf = Buffer.from('%PDF-1.1\n1 0 obj<<>>endobj\ntrailer<<>>\n%%EOF\n')
  expect((await request.post('/api/v1/files/upload', {
    headers, data: { path: folder + '/sheet.pdf', data: pdf.toString('base64') },
  })).ok()).toBe(true)
  await page.goto('/?view=files&fileNode=local&file=' + folder + '/&token=browser-admin-token')
  const item = (name: string) => page.locator('.pane .item').filter({ hasText: name })
  await expect(item('note.txt')).toBeVisible()
  await item('note.txt').click()
  await page.getByRole('button', { name: '详情', exact: true }).click()
  await page.getByRole('textbox', { name: '八进制权限' }).fill('0644')
  await page.getByRole('button', { name: '保存权限' }).click()
  await expect(page.locator('.detail')).toContainText('0644')
  await page.getByRole('button', { name: '收藏', exact: true }).click()
  await expect(page.getByRole('button', { name: '取消收藏' })).toBeVisible()
  await page.locator('.explorer input[type=file]').setInputFiles({ name: 'note.txt', mimeType: 'text/plain', buffer: Buffer.from('new') })
  await page.getByRole('button', { name: '覆盖并保留旧版本' }).click()
  await expect(item('note.txt')).toBeVisible()
  await item('note.txt').click()
  await page.getByRole('button', { name: '打开 note.txt' }).click()
  await expect(page.locator('dialog pre')).toHaveText('new')
  await page.getByRole('button', { name: '关闭', exact: true }).click()
  await item('note.txt').click()
  const details = page.getByRole('button', { name: '详情', exact: true })
  if (await details.getAttribute('aria-pressed') !== 'true') await details.click()
  await expect(page.locator('.versions')).toBeVisible()
  await page.locator('.versions button').first().click()
  await item('note.txt').click()
  await page.getByRole('button', { name: '打开 note.txt' }).click()
  await expect(page.locator('dialog pre')).toHaveText('old')
  await page.getByRole('button', { name: '关闭', exact: true }).click()
  await item('sheet.pdf').click()
  await page.getByRole('button', { name: '打开 sheet.pdf' }).click()
  await expect(page.locator('iframe[title="PDF 预览"]')).toBeVisible()
})

