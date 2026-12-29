import { expect, test } from '@playwright/test'
import { openTools } from './mobile-navigation'

test('SNMP, rsync, and VPN workspaces open', async ({ page }) => {
  await page.goto('/?view=snmp&token=browser-admin-token')
  await expect(page.getByRole('heading', { name: 'SNMP' })).toBeVisible()
  await expect(page.locator('section[aria-label="SNMP"]')).toContainText('监听')
  await openTools(page, '文件服务')
  await page.getByRole('button', { name: 'rsync', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'rsync' })).toBeVisible()
  await openTools(page, '网络与连接')
  await page.getByRole('button', { name: 'VPN', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'VPN' })).toBeVisible()
})
