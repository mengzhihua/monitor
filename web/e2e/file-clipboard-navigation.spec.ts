import { expect, test } from '@playwright/test'

for (const scenario of ['copy', 'move', 'replace'] as const) {
  test('navigating during a paste keeps the acknowledged item with its clipboard: ' + scenario, async ({ page, request, baseURL }, info) => {
    const folder = 'clipboard-' + scenario + '-' + info.project.name
    const headers = { Authorization: 'Bearer browser-admin-token', Origin: baseURL! }
    async function post(path: string, data: Record<string, unknown>) {
      const response = await request.post('/api/v1/' + path, { headers, data })
      expect(response.ok()).toBe(true)
      return response
    }
    await post('plugins/cloud-desktop', { enabled: true })
    for (const path of [folder, folder + '/dest']) await post('files/mkdir', { path })
    for (const name of ['a.txt', 'b.txt', 'c.txt']) await post('files/upload', { path: folder + '/' + name, data: '' })
    await page.goto('/?view=files&fileNode=local&file=' + folder + '/&token=browser-admin-token')
    const item = (name: string) => page.locator('.pane .item').filter({ hasText: name })
    const tool = (name: string) => page.locator('.toolbar').getByRole('button', { name, exact: true })
    async function openDestination() {
      await item('dest').click()
      await page.getByRole('button', { name: '打开 dest', exact: true }).click()
      await expect(page.getByRole('textbox', { name: '地址' })).toHaveValue('/' + folder + '/dest')
    }
    await page.getByRole('button', { name: '列表视图' }).click()
    for (const name of ['a.txt', 'b.txt']) await item(name).getByRole('checkbox').click()
    const move = scenario === 'move'
    await tool(move ? '剪切' : '复制').click()
    await openDestination()

    let release!: () => void
    const hold = new Promise<void>(resolve => { release = resolve })
    const writes: string[] = []
    let committed = false
    await page.route('**/api/v1/files/' + (move ? 'move' : 'copy') + '?*', async route => {
      writes.push(route.request().postDataJSON().path)
      if (writes.length > 1) return route.continue()
      const response = await route.fetch()
      expect(response.ok()).toBe(true)
      committed = true
      await hold
      await route.fulfill({ response })
    })
    try {
      await tool('粘贴').click()
      await expect.poll(() => committed).toBe(true)
      await page.getByRole('navigation', { name: '文件路径' }).getByRole('button', { name: folder }).click()
      await expect(item('c.txt')).toBeVisible()
      if (scenario === 'replace') {
        await item('c.txt').click()
        await tool('复制').click()
      }
      await openDestination()
      await expect(item('a.txt')).toBeVisible()
      if (scenario === 'replace') {
        await tool('粘贴').click()
        await expect(item('c.txt')).toBeVisible()
        release()
        await page.unrouteAll({ behavior: 'wait' })
        await expect(page.locator('.browser footer')).toContainText('的 1 项')
        expect(writes).toEqual([folder + '/a.txt', folder + '/c.txt'])
      } else {
        await expect(tool('粘贴')).toBeDisabled()
        release()
        await expect(tool('粘贴')).toBeEnabled()
        expect(writes).toEqual([folder + '/a.txt'])
        await tool('粘贴').click()
        await expect(item('b.txt')).toBeVisible()
        expect(writes).toEqual([folder + '/a.txt', folder + '/b.txt'])
      }
      const files = await (await post('files/list', { path: folder + '/dest' })).json()
      expect(files.map((f: { name: string }) => f.name).sort()).toEqual(['a.txt', scenario === 'replace' ? 'c.txt' : 'b.txt'])
    } finally {
      release()
      await page.unrouteAll({ behavior: 'wait' })
    }
  })
}
