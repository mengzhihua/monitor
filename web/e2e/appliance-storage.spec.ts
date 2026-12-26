import { expect, test } from '@playwright/test'
import { openTools } from './mobile-navigation'

test('storage and share workspaces show local inventory', async ({ page }) => {
  await page.goto('/?view=storage&token=browser-admin-token')
  await expect(page.getByRole('heading', { name: '存储管理' })).toBeVisible()
  await expect(page.getByRole('heading', { name: '存储卷' })).toBeVisible()
  await expect(page.locator('section[aria-label="存储管理"] li').first()).toBeVisible()
  await openTools(page)
  await page.getByRole('button', { name: '共享与安全', exact: true }).click()
  await expect(page.getByRole('heading', { name: '共享与安全' })).toBeVisible()
  await expect(page.getByRole('heading', { name: '文件服务' })).toBeVisible()
  await expect(page.locator('section[aria-label="共享与安全"]').getByText('SMB', { exact: true })).toBeVisible()
})
