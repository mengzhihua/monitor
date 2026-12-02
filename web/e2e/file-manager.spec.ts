import { expect, test } from '@playwright/test'
import { readFile } from 'node:fs/promises'
import { openTools } from './mobile-navigation'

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
  await page.locator('.item.host').filter({ hasText: 'browser-test' }).click()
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
  await pane.locator('.menu').getByRole('button', {name:'重命名'}).click()
  await page.getByRole('textbox', {name:'名称'}).fill('shared.txt')
  await page.getByRole('button', { name:'确定',exact:true }).click()
  await item('shared.txt').click()
  await tool('分享').click()
  const url = await page.getByLabel('分享链接').inputValue()
  expect(new URL(url).searchParams.has('token')).toBe(false)
  await page.goto(url)
  await expect(item('shared.txt')).toHaveAttribute('aria-pressed','true')
  await tool('压缩').click()
  await item('.zip').click({button:'right'})
  await pane.locator('.menu').getByRole('button',{name:'解压'}).click()
  await expect(pane.locator('.folder')).toHaveCount(1)
  await tool('分享').click()
  const directoryURL = await page.getByLabel('分享链接').inputValue()
  await page.goto(directoryURL)
  await expect(pane.getByRole('heading', {name:folder})).toBeVisible()
  await expect(item('shared.txt')).toBeVisible()
  await item('shared.txt').click()
  await tool('复制').click()
  await tool('粘贴').click()
  const duplicate = item('shared 副本.txt')
  await duplicate.click()
  await tool('剪切').click()
  const extracted = pane.locator('.item').filter({has:page.locator('.folder')})
  await extracted.dblclick()
  await tool('粘贴').click()
  await expect(duplicate).toBeVisible()
  await tool('上级').click()
  await expect(item('shared.txt')).toBeVisible()
  await expect(duplicate).toHaveCount(0)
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
  await expect(page.locator('.pane [role=alert]')).toContainText('b.txt')
  await expect(item('a.txt')).toBeVisible()
  await item('b.txt').click()
  await tool('重命名').click()
  await page.getByRole('textbox', { name: '名称' }).fill('original.txt')
  await page.getByRole('button', { name: '确定', exact: true }).click()
  await expect(item('original.txt')).toBeVisible()
  await tool('粘贴').click()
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
