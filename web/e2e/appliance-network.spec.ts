import { expect, test } from '@playwright/test'
import { openTools } from './mobile-navigation'

test('download, network, and advisor workspaces open', async ({ page }) => {
  await page.goto('/?view=network&token=browser-admin-token')
  await expect(page.getByRole('heading', { name: '网络' })).toBeVisible()
  await expect(page.locator('section[aria-label="网络"]')).toContainText('默认网关')
  await expect(page.locator('section[aria-label="网络"] li').first()).toBeVisible()
  await openTools(page, '账户与安全')
  await page.getByRole('button', { name: '安全顾问', exact: true }).click()
  await expect(page.getByRole('heading', { name: '安全顾问' })).toBeVisible()
  await expect(page.getByRole('heading', { name: '监听端口' })).toBeVisible()
  await openTools(page, '应用与插件')
  await page.getByRole('button', { name: '下载中心', exact: true }).click()
  await expect(page.getByRole('heading', { name: '下载中心' })).toBeVisible()
  await expect(page.getByRole('textbox', { name: '下载地址' })).toBeVisible()
})
