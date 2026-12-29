import { expect, test } from '@playwright/test'
import { openTools } from './mobile-navigation'

test('mail, NTP server, and syslog workspaces open', async ({ page }) => {
  await page.goto('/?view=mail&token=browser-admin-token')
  await expect(page.getByRole('heading', { name: '邮件' })).toBeVisible()
  await expect(page.locator('section[aria-label="邮件"]')).toContainText('smtp')
  await openTools(page, '系统与设备')
  await page.getByRole('button', { name: 'NTP 服务', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'NTP 服务' })).toBeVisible()
  await expect(page.locator('section[aria-label="NTP 服务"]')).toContainText('123')
  await openTools(page, '系统与设备')
  await page.getByRole('button', { name: 'Syslog', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'Syslog' })).toBeVisible()
})
