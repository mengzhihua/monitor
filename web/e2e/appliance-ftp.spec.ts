import { expect, test } from '@playwright/test'
import { openTools } from './mobile-navigation'

test('FTP, RADIUS, and TFTP workspaces open', async ({ page }) => {
  await page.goto('/?view=ftp&token=browser-admin-token')
  await expect(page.getByRole('heading', { name: 'FTP' })).toBeVisible()
  await expect(page.locator('section[aria-label="FTP"]')).toContainText('端口')
  await openTools(page, '账户与安全')
  await page.getByRole('button', { name: 'RADIUS', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'RADIUS' })).toBeVisible()
  await expect(page.locator('section[aria-label="RADIUS"]')).toContainText('1812')
  await openTools(page, '文件服务')
  await page.getByRole('button', { name: 'TFTP', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'TFTP' })).toBeVisible()
  await expect(page.locator('section[aria-label="TFTP"]')).toContainText('69')
})
