import { expect, test } from '@playwright/test'

const token = 'browser-admin-token'

test.beforeEach(async ({ request, baseURL }) => {
  const response = await request.post('/api/v1/plugins/cloud-desktop', {
    headers: { Authorization: 'Bearer ' + token, Origin: baseURL! },
    data: { enabled: true },
  })
  expect(response.ok()).toBe(true)
})

for (const [action, endpoint] of [['新建文件', 'upload'], ['新建文件夹', 'mkdir']] as const) {
  test(action + ' keeps an invalid name in the dialog until corrected', async ({ page }, info) => {
    await page.goto('/?view=files&fileNode=local&file=/&token=' + token)
    const writes: string[] = []
    page.on('request', req => {
      if (new URL(req.url()).pathname === '/api/v1/files/' + endpoint) writes.push(req.postDataJSON().path)
    })
    await page.getByRole('button', { name: action, exact: true }).click()
    const dialog = page.locator('dialog.prompt')
    const name = dialog.getByRole('textbox', { name: '名称' })
    const confirm = dialog.getByRole('button', { name: '确定', exact: true })
    await name.fill('名字/尚未改好')
    await confirm.click()
    await expect(dialog.getByRole('alert')).toBeVisible()
    await expect(name).toHaveValue('名字/尚未改好')
    expect(writes).toEqual([])

    const corrected = '改好的名称-' + endpoint + '-' + info.project.name
    await name.fill(corrected)
    await name.press('Enter')
    await expect(dialog).toBeHidden()
    await expect(page.locator('.pane .item').filter({ hasText: corrected })).toHaveAttribute('aria-pressed', 'true')
    expect(writes).toEqual([corrected])
  })
}

test('a rename conflict preserves the draft and both files while the user corrects the name', async ({ page, request, baseURL }, info) => {
  const headers = { Authorization: 'Bearer ' + token, Origin: baseURL! }
  const folder = 'rename-conflict-' + info.project.name
  const mkdir = await request.post('/api/v1/files/mkdir', { headers, data: { path: folder } })
  expect(mkdir.ok()).toBe(true)
  const source = '待修改.txt'
  const existing = '已存在.txt'
  const corrected = '改名完成.txt'
  for (const [name, content] of [[source, 'source'], [existing, 'existing']]) {
    const upload = await request.post('/api/v1/files/upload', {
      headers, data: { path: folder + '/' + name, data: Buffer.from(content).toString('base64') },
    })
    expect(upload.ok()).toBe(true)
  }
  const params = new URLSearchParams({ view: 'files', fileNode: 'local', file: folder + '/' + source, token })
  await page.goto('/?' + params)
  await page.getByRole('button', { name: '重命名', exact: true }).click()
  const dialog = page.locator('dialog.prompt')
  const name = dialog.getByRole('textbox', { name: '名称' })
  await expect(name).toHaveValue(source)
  await name.fill(existing)
  await name.press('Enter')
  await expect(dialog.getByRole('alert')).toContainText('已存在')
  await expect(name).toHaveValue(existing)

  const renameURL = '**/api/v1/files/rename?*'
  let release!: () => void
  const hold = new Promise<void>(resolve => { release = resolve })
  let writes = 0
  await page.route(renameURL, async route => {
    writes++
    await hold
    await route.continue()
  })
  try {
    await name.fill(corrected)
    await name.press('Enter')
    await expect.poll(() => writes).toBe(1)
    await expect(dialog.locator('button.primary')).toBeDisabled()
    await page.keyboard.press('Enter')
  } finally {
    release()
  }
  await expect(dialog).toBeHidden()
  await expect(page.locator('.pane .item').filter({ hasText: corrected })).toHaveAttribute('aria-pressed', 'true')
  await expect(page.locator('.pane .item').filter({ hasText: source })).toHaveCount(0)
  expect(writes).toBe(1)
  for (const [filename, content] of [[corrected, 'source'], [existing, 'existing']]) {
    const read = await request.post('/api/v1/files/read', { headers, data: { path: folder + '/' + filename } })
    expect(read.ok()).toBe(true)
    expect(await read.json()).toBe(Buffer.from(content).toString('base64'))
  }
})

test('saved items can be located after a list retry without repeating the write or losing filters', async ({ page, request, baseURL }, info) => {
  const headers = { Authorization: 'Bearer ' + token, Origin: baseURL! }
  const folder = 'saved-item-' + info.project.name
  expect((await request.post('/api/v1/files/mkdir', { headers, data: { path: folder } })).ok()).toBe(true)
  for (let i = 1; i <= 100; i++) {
    const path = folder + '/item-' + i + '.txt'
    expect((await request.post('/api/v1/files/upload', { headers, data: { path, data: '' } })).ok()).toBe(true)
  }
  await page.goto('/?' + new URLSearchParams({ view: 'files', fileNode: 'local', file: folder + '/', token }))
  const button = (name: string) => page.getByRole('button', { name, exact: true })
  const search = page.getByRole('textbox', { name: '搜索' })
  const item = (name: string) => page.locator('.pane .item').filter({ hasText: name })
  const dialog = page.locator('dialog.prompt')
  const saveAs = async (action: string, value: string) => {
    await button(action).click()
    await dialog.getByRole('textbox', { name: '名称' }).fill(value)
    await dialog.getByRole('button', { name: '确定' }).click()
    await expect(dialog).toBeHidden()
  }
  await expect(item('item-100.txt')).toBeAttached()
  await search.fill('item-')
  await button('文档').click()
  await button('列表视图').click()
  let writes = 0
  page.on('request', req => { if (new URL(req.url()).pathname === '/api/v1/files/upload') writes++ })
  await page.route('**/api/v1/files/list?*', route => route.fulfill({ status: 503, body: '目录暂时不可用' }), { times: 1 })
  await saveAs('新建文件', 'item-101.txt')
  await expect(page.locator('.pane').getByRole('alert')).toContainText('已保存「item-101.txt」')
  await button('重新读取').click()
  await expect(item('item-101.txt')).toHaveAttribute('aria-pressed', 'true')
  await expect(button('上一页')).toBeEnabled()
  expect(writes).toBe(1)

  await saveAs('重命名', 'item-75a.txt')
  await expect(item('item-75a.txt')).toHaveAttribute('aria-pressed', 'true')
  await expect(item('item-75a.txt')).toBeInViewport()
  await expect(button('上一页')).toBeDisabled()

  await saveAs('重命名', 'item-75a.png')
  await expect(page.locator('.browser footer')).toContainText('当前筛选')
  await expect(search).toHaveValue('item-')
  await expect(button('文档')).toHaveAttribute('aria-pressed', 'true')
  await expect(page.locator('.pane .item.chosen')).toHaveCount(0)
  await button('图片').click()
  await expect(item('item-75a.png')).toBeVisible()
})
