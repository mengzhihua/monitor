import { expect, test } from '@playwright/test'
import { openTools } from './mobile-navigation'

test('photos, media, and USB workspaces open', async ({ page, request, baseURL }, info) => {
  const headers = { Authorization: 'Bearer browser-admin-token', Origin: baseURL! }
  expect((await request.post('/api/v1/plugins/cloud-desktop', { headers, data: { enabled: true } })).ok()).toBe(true)
  const name = 'shot-' + info.project.name + '.jpg'
  expect((await request.post('/api/v1/files/upload', {
    headers, data: { path: name, data: Buffer.from('jpeg').toString('base64') },
  })).ok()).toBe(true)
  await page.goto('/?view=photos&token=browser-admin-token')
  await expect(page.getByRole('heading', { name: '照片' })).toBeVisible()
  await expect(page.getByRole('button', { name: name })).toBeVisible()
  await page.getByRole('button', { name: name }).click()
  await expect(page.getByRole('img', { name: '照片预览' })).toBeVisible()
  await openTools(page, '应用与插件')
  await page.getByRole('button', { name: '影音', exact: true }).click()
  await expect(page.getByRole('heading', { name: '影音' })).toBeVisible()
  await openTools(page, '系统与设备')
  await page.getByRole('button', { name: 'USB 设备', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'USB 设备' })).toBeVisible()
})
