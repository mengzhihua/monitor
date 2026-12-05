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
    await expect(page.locator('.pane .item').filter({ hasText: corrected })).toBeVisible()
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
  await expect(page.locator('.pane .item').filter({ hasText: corrected })).toBeVisible()
  await expect(page.locator('.pane .item').filter({ hasText: source })).toHaveCount(0)
  expect(writes).toBe(1)
  for (const [filename, content] of [[corrected, 'source'], [existing, 'existing']]) {
    const read = await request.post('/api/v1/files/read', { headers, data: { path: folder + '/' + filename } })
    expect(read.ok()).toBe(true)
    expect(await read.json()).toBe(Buffer.from(content).toString('base64'))
  }
})
