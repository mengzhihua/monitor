import { expect, test } from '@playwright/test'
import { openTools } from './mobile-navigation'

test('reverse proxy, iSCSI, and firewall workspaces open', async ({ page }) => {
  await page.goto('/?view=proxy&token=browser-admin-token')
  await expect(page.getByRole('heading', { name: '反向代理' })).toBeVisible()
  await openTools(page, '存储与备份')
  await page.getByRole('button', { name: 'iSCSI', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'iSCSI' })).toBeVisible()
  await openTools(page, '账户与安全')
  await page.getByRole('button', { name: '防火墙', exact: true }).click()
  await expect(page.getByRole('heading', { name: '防火墙' })).toBeVisible()
  await page.goto('/?view=resources&token=browser-admin-token')
  await expect(page.getByRole('heading', { name: '资源监视器' })).toBeVisible()
  await expect(page.getByRole('heading', { name: '磁盘' })).toBeVisible()
  await expect(page.getByRole('heading', { name: '网络' })).toBeVisible()
})
