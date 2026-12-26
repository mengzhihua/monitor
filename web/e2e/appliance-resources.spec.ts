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

test('local resource monitor shows host specifications and never displays stale clocks', async ({ page }) => {
  let stale = false
  await page.route('**/api/v1/resource-monitor', route => route.fulfill({ json: {
    cpu_percent: 2, memory_used: 128, memory_total: 256, memory_percent: 50, disks: [], networks: [], processes: [],
    hardware: { cpu_model: 'Fixture 9900', memory_bytes: 16 * 2 ** 30, memory_type: 'DDR5', modules: [{ configured_mt: 4800 }] },
    readings: { 'hardware.cpu_frequency': { at: Math.floor(Date.now() / 1000), values: { average: 2650 }, stale } },
  } }))
  await page.goto('/?view=resources&token=browser-admin-token')
  const panel = page.getByRole('region', { name: '资源监视器', exact: true })
  await expect(panel).toContainText('Fixture 9900')
  await expect(panel).toContainText('4800 MT/s')
  await expect(panel).toContainText('2.65 GHz')
  stale = true
  await panel.getByRole('button', { name: '刷新', exact: true }).click()
  await expect(panel).not.toContainText('2.65 GHz')
  await expect(panel).toContainText('数据过期')
})
