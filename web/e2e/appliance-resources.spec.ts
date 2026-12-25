import { expect, test } from '@playwright/test'
import { openTools } from './mobile-navigation'

test('resource monitor, accounts, and DDNS workspaces open', async ({ page }) => {
  await page.goto('/?view=resources&token=browser-admin-token')
  await expect(page.getByRole('heading', { name: '资源监视器' })).toBeVisible()
  await expect(page.locator('section[aria-label="资源监视器"]')).toContainText('CPU')
  await expect(page.locator('section[aria-label="资源监视器"]')).toContainText('内存')
  await openTools(page)
  await page.getByRole('button', { name: '用户与群组', exact: true }).click()
  await expect(page.getByRole('heading', { name: '用户与群组' })).toBeVisible()
  await expect(page.getByRole('heading', { name: '用户', exact: true })).toBeVisible()
  await openTools(page)
  await page.getByRole('button', { name: 'DDNS', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'DDNS' })).toBeVisible()
})
