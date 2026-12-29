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
  await openTools(page, '文件服务')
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

test('capacity pressure, unavailable data and degraded RAID stay distinct', async ({ page }, info) => {
  const GiB = 1024 ** 3
  const base = { mount: '/volume1', device: '/dev/md0', fstype: 'btrfs', total: 100 * GiB, free: 10 * GiB, used: 89 * GiB }
  const snapshot = {
    volumes: [
      { ...base, mount: '/volume2', device: '/dev/md2', free: 15 * GiB, used: 85 * GiB },
      { ...base, mount: '/image', device: 'installer', fstype: 'iso9660', free: 0, read_only: true },
      { ...base, mount: '/data', device: 'external', total: 0, free: 0, used: 0 }, base,
    ],
    arrays: [
      { name: 'md0', level: 'raid5', state: 'active', devices: ['sda', 'sdb', 'sdc', 'sdd'], active: 2, expected: 3, failed: ['sdb'], spares: ['sdd'], operation: 'recovery', progress: 31.4 },
      { name: 'md2', level: 'raid1', state: 'active', devices: ['sde', 'sdf'], active: 2, expected: 2, operation: 'check', progress: 0 },
    ],
    smart_available: true,
    disks: [
      { name: 'sda', model: 'NVMe', size: 100 * GiB, smart: 'passed', rotational: false, temperature: 35, power_on_hours: 551, power_cycles: 0, percentage_used: 8 },
      { name: 'sdb', size: 100 * GiB, smart: 'failed', temperature: 44 }, { name: 'sdc', size: 100 * GiB, smart: 'unavailable' },
      { name: 'sdd', size: 100 * GiB, smart: 'standby' },
    ],
  }
  await page.route('**/api/v1/storage', route => route.fulfill({ json: snapshot }))
  await page.goto('/?view=storage&token=browser-admin-token')
  const panel = page.getByRole('region', { name: '存储管理', exact: true })
  const cards = panel.getByRole('list', { name: '挂载卷列表' }).getByRole('listitem')
  await expect(cards).toHaveCount(4)
  await expect(cards.first()).toContainText('/volume1')
  await expect(cards.filter({ hasText: '空间紧张' })).toHaveCount(1)
  await expect(cards.filter({ hasText: '/image' })).toContainText('只读')
  await expect(cards.filter({ hasText: '/data' })).toContainText('容量未知')
  await expect(cards.filter({ hasText: '/data' }).getByRole('progressbar')).toHaveCount(0)
  const arrays = panel.getByRole('list', { name: '阵列列表' })
  await expect(arrays).toContainText('降级')
  await expect(arrays).toContainText('故障盘 sdb')
  await expect(arrays).toContainText('热备盘 sdd')
  await expect(arrays.getByRole('progressbar', { name: 'md0 操作进度' })).toHaveAttribute('value', '31.4')
  await expect(arrays.getByRole('progressbar', { name: 'md2 操作进度' })).toHaveAttribute('value', '0')
  const disks = panel.getByRole('list', { name: '磁盘列表' })
  await expect(disks).toContainText('通电 551 小时')
  await expect(disks).toContainText('上电 0 次')
  await expect(disks).toContainText('SMART 故障')
  await expect(disks).toContainText('SMART 无法读取')
  await expect(disks).toContainText('SMART 待机，已跳过')
  await expect(panel).toContainText('2 / 4')
  expect(await panel.evaluate(el => el.scrollWidth <= el.clientWidth + 1)).toBe(true)
  await page.screenshot({ path: info.outputPath('storage-fixture.png') })
  await panel.getByRole('button', { name: '只看紧张卷 (1)' }).click()
  await expect(cards).toHaveCount(1)
  await panel.getByLabel('可用空间提示阈值').selectOption('15')
  await expect(cards).toHaveCount(2)
  await panel.getByLabel('搜索存储卷').fill('MD2')
  await expect(cards).toHaveCount(1)
  await expect(cards).toContainText('/volume2')
  await panel.getByLabel('搜索存储卷').fill('not-present')
  await panel.getByRole('button', { name: '清除筛选' }).click()
  await expect(cards).toHaveCount(4)
})
