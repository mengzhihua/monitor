import { expect, test } from '@playwright/test'
import { openTools } from './mobile-navigation'

test('DHCP, DNS server, and Bonjour workspaces open', async ({ page }) => {
  await page.goto('/?view=dhcp&token=browser-admin-token')
  await expect(page.getByRole('heading', { name: 'DHCP' })).toBeVisible()
  await openTools(page, '网络与连接')
  await page.getByRole('button', { name: 'DNS 服务', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'DNS 服务' })).toBeVisible()
  await expect(page.locator('section[aria-label="DNS 服务"]')).toContainText('监听')
  await openTools(page, '网络与连接')
  await page.getByRole('button', { name: 'Bonjour', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'Bonjour' })).toBeVisible()
})
