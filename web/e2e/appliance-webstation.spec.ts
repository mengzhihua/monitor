import { expect, test } from '@playwright/test'
import { openTools } from './mobile-navigation'

test('WS-Discovery, MariaDB, and Web Station workspaces open', async ({ page }) => {
  await page.goto('/?view=wsd&token=browser-admin-token')
  await expect(page.getByRole('heading', { name: 'WS-Discovery' })).toBeVisible()
  await expect(page.locator('section[aria-label="WS-Discovery"]')).toContainText('3702')
  await openTools(page)
  await page.getByRole('button', { name: 'MariaDB', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'MariaDB' })).toBeVisible()
  await expect(page.locator('section[aria-label="MariaDB"]')).toContainText('端口')
  await openTools(page)
  await page.getByRole('button', { name: '网站服务', exact: true }).click()
  await expect(page.getByRole('heading', { name: '网站服务' })).toBeVisible()
  await expect(page.locator('section[aria-label="网站服务"]')).toContainText('80')
})
