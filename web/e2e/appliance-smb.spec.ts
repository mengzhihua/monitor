import { expect, test } from '@playwright/test'
import { openTools } from './mobile-navigation'

test('SMB, NFS, and Time Machine workspaces open', async ({ page }) => {
  await page.goto('/?view=smb&token=browser-admin-token')
  await expect(page.getByRole('heading', { name: 'SMB' })).toBeVisible()
  await expect(page.locator('section[aria-label="SMB"]')).toContainText('445')
  await openTools(page)
  await page.getByRole('button', { name: 'NFS', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'NFS' })).toBeVisible()
  await expect(page.locator('section[aria-label="NFS"]')).toContainText('2049')
  await openTools(page)
  await page.getByRole('button', { name: '时间机器', exact: true }).click()
  await expect(page.getByRole('heading', { name: '时间机器' })).toBeVisible()
  await expect(page.locator('section[aria-label="时间机器"]')).toContainText('时间机器')
})
