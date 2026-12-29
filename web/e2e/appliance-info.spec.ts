import { expect, test } from '@playwright/test'
import { openTools } from './mobile-navigation'

test('info center, UPS, and snapshot workspaces open', async ({ page }) => {
  await page.goto('/?view=info&token=browser-admin-token')
  await expect(page.getByRole('heading', { name: '信息中心' })).toBeVisible()
  await expect(page.locator('section[aria-label="信息中心"]')).toContainText('主机名')
  await expect(page.locator('section[aria-label="信息中心"]')).toContainText('运行时间')
  await openTools(page, '系统与设备')
  await page.getByRole('button', { name: 'UPS', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'UPS' })).toBeVisible()
  await openTools(page, '存储与备份')
  await page.getByRole('button', { name: '快照', exact: true }).click()
  await expect(page.getByRole('heading', { name: '快照' })).toBeVisible()
})
