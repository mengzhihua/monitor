import { expect, test } from '@playwright/test'
import { openTools } from './mobile-navigation'

test('printer, DLNA, and auto-block workspaces open', async ({ page }) => {
  await page.goto('/?view=printers&token=browser-admin-token')
  await expect(page.getByRole('heading', { name: '打印机' })).toBeVisible()
  await expect(page.locator('section[aria-label="打印机"]')).toContainText('631')
  await openTools(page, '应用与插件')
  await page.getByRole('button', { name: '媒体服务器', exact: true }).click()
  await expect(page.getByRole('heading', { name: '媒体服务器' })).toBeVisible()
  await openTools(page, '账户与安全')
  await page.getByRole('button', { name: '自动封锁', exact: true }).click()
  await expect(page.getByRole('heading', { name: '自动封锁' })).toBeVisible()
})
