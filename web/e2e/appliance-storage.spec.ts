import { expect, test } from '@playwright/test'
import { openTools } from './mobile-navigation'

test('storage and share workspaces show local inventory', async ({ page }) => {
  await page.goto('/?view=storage&token=browser-admin-token')
  await expect(page.getByRole('heading', { name: '存储管理' })).toBeVisible()
  await expect(page.getByRole('heading', { name: '存储卷' })).toBeVisible()
  await expect(page.locator('section[aria-label="存储管理"] li').first()).toBeVisible()
  const usage = page.getByRole('region', { name: '监控历史占用' })
  await expect(usage).toContainText('预写日志')
  await expect(usage).toContainText('原始数据块')
  await openTools(page)
  await page.getByRole('button', { name: '共享与安全', exact: true }).click()
  await expect(page.getByRole('heading', { name: '共享与安全' })).toBeVisible()
  await expect(page.getByRole('heading', { name: '文件服务' })).toBeVisible()
  await expect(page.getByText('SMB', { exact: true })).toBeVisible()
})

test('storage distinguishes archived bytes, idle writes, refresh failure and lost access', async ({ page }) => {
  const panel = page.getByRole('region', { name: '存储管理', exact: true })
  const history = panel.getByRole('region', { name: '监控历史占用' })
  const snapshot = {
    disks: [], volumes: [], arrays: [], smart_available: true,
    history: {
      tiers: [
        { tier: 0, update_every: 1, bytes: 8192, blocks: 3, retention: 86400, retention_bytes: 16384 },
        { tier: 1, update_every: 60, bytes: 4096, blocks: 1 },
      ],
      persistence: { wal_bytes: 1024, checkpoint_bytes: 3072, checkpoints_written: 11, checkpoints_skipped: 4 },
    },
  }
  let status = 200
  await page.route('**/api/v1/storage', route => status === 200 ? route.fulfill({ json: snapshot }) : route.fulfill({ status, body: 'inventory unavailable' }))
  await page.goto('/?view=storage&token=browser-admin-token')
  await expect(history.locator('strong')).toHaveText('16 KiB')
  await expect(history.getByRole('progressbar')).toHaveAttribute('value', '8192')
  await expect(history.getByRole('progressbar')).toHaveAttribute('max', '16384')
  await expect(history).toContainText('跳过 4 次')
  expect(await panel.evaluate(el => el.scrollWidth <= el.clientWidth + 1)).toBe(true)

  const refresh = panel.getByRole('button', { name: '刷新' })
  status = 503
  await refresh.click()
  await expect(panel.getByRole('alert')).toContainText('上次读取')
  await expect(history).toBeVisible()
  status = 200
  snapshot.history.persistence.wal_bytes += 1024
  await refresh.click()
  await expect(history.locator('strong')).toHaveText('17 KiB')
  await expect(panel.getByRole('alert')).toHaveCount(0)
  status = 403
  await refresh.click()
  await expect(panel.getByRole('alert')).toContainText('403')
  await expect(history).toHaveCount(0)
})
