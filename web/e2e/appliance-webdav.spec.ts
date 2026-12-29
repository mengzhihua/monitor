import { expect, test } from '@playwright/test'
import { openTools } from './mobile-navigation'

test('WebDAV, SSH, and Telnet workspaces open', async ({ page }) => {
  await page.goto('/?view=webdav&token=browser-admin-token')
  await expect(page.getByRole('heading', { name: 'WebDAV' })).toBeVisible()
  await expect(page.locator('section[aria-label="WebDAV"]')).toContainText('5005')
  await openTools(page, '网络与连接')
  await page.getByRole('button', { name: 'SSH', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'SSH' })).toBeVisible()
  await expect(page.locator('section[aria-label="SSH"]')).toContainText('端口')
  await openTools(page, '网络与连接')
  await page.getByRole('button', { name: 'Telnet', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'Telnet' })).toBeVisible()
  await expect(page.locator('section[aria-label="Telnet"]')).toContainText('23')
})
