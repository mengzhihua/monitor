import { expect, test } from '@playwright/test'
import { openTools } from './mobile-navigation'

test('LDAP, quota, and AFP workspaces open', async ({ page }) => {
  await page.goto('/?view=ldap&token=browser-admin-token')
  await expect(page.getByRole('heading', { name: 'LDAP' })).toBeVisible()
  await expect(page.locator('section[aria-label="LDAP"]')).toContainText('389')
  await openTools(page, '存储与备份')
  await page.getByRole('button', { name: '配额', exact: true }).click()
  await expect(page.getByRole('heading', { name: '配额' })).toBeVisible()
  await openTools(page, '文件服务')
  await page.getByRole('button', { name: 'AFP', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'AFP' })).toBeVisible()
})
