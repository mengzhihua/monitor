import { expect, test } from '@playwright/test'
import { openTools } from './mobile-navigation'

test('antivirus, certificate, and lockout workspaces open', async ({ page }) => {
  await page.goto('/?view=antivirus&token=browser-admin-token')
  await expect(page.getByRole('heading', { name: '杀毒' })).toBeVisible()
  await expect(page.locator('section[aria-label="杀毒"]')).toContainText('杀毒')
  await openTools(page, '账户与安全')
  await page.getByRole('button', { name: '证书', exact: true }).click()
  await expect(page.getByRole('heading', { name: '证书' })).toBeVisible()
  await expect(page.locator('section[aria-label="证书"]')).toContainText('证书')
  await openTools(page, '账户与安全')
  await page.getByRole('button', { name: '账号保护', exact: true }).click()
  await expect(page.getByRole('heading', { name: '账号保护' })).toBeVisible()
  await expect(page.locator('section[aria-label="账号保护"]')).toContainText('账号保护')
})
