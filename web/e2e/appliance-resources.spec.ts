import { expect, test, type Page, type Route } from '@playwright/test'
import { openTools } from './mobile-navigation'

test('resource monitor, accounts, and DDNS workspaces open', async ({ page }) => {
  await page.goto('/?view=resources&token=browser-admin-token')
  await expect(page.getByRole('heading', { name: '资源监视器' })).toBeVisible()
  const panel = page.getByRole('region', { name: '资源监视器', exact: true })
  await expect(panel.getByRole('meter', { name: 'CPU 使用率' })).toBeVisible()
  await expect(panel.getByRole('meter', { name: '内存使用率' })).toBeVisible()
  await expect(panel.getByRole('heading', { name: '进程' })).toBeVisible()
  await openTools(page, '账户与安全')
  await page.getByRole('button', { name: '用户与群组', exact: true }).click()
  await expect(page.getByRole('heading', { name: '用户与群组' })).toBeVisible()
  await expect(page.getByRole('heading', { name: '用户', exact: true })).toBeVisible()
  await openTools(page, '网络与连接')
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
  await expect(panel.getByText('手动快照')).toHaveCount(2)
  await expect(panel.getByRole('button', { name: '暂停更新' })).toHaveCount(0)
  stale = true
  await panel.getByRole('button', { name: '刷新', exact: true }).click()
  await expect(panel).not.toContainText('2.65 GHz')
  await expect(panel).toContainText('数据过期')
})

// Deliberately skew the server clock to ensure expiry uses sample age.
function reading(t: number, mhz: number, idle = 80, used = 512) {
  const at = 1700000000 + t
  return { captured_at: at, update_every: 1, readings: {
    'hardware.cpu_frequency': { at, values: { average: mhz } },
    'hardware.power': { at, values: { package: t } },
    'system.cpu': { at, values: { idle } },
    'system.ram': { at, values: { used } },
  } }
}
async function resources(page: Page, live: (route: Route, order: number) => Promise<void>) {
  const calls = { full: 0, live: 0 }
  const pausedAt = new Date()
  await page.clock.install({ time: new Date(pausedAt.getTime() - 60_000) })
  await page.clock.pauseAt(pausedAt)
  await page.route('**/api/v1/resource-monitor', route => route.fulfill({ json: {
    cpu_percent: 10, memory_used: 128, memory_total: 2 ** 30, memory_percent: 0, disks: [], networks: [],
    processes: [{ name: 'job-' + ++calls.full, pid: 42, cpu: 4, memory: 0 }],
    hardware: { cpu_model: 'Fixture CPU' }, ...reading(calls.full * 10, calls.full * 1200),
  } }))
  await page.route('**/api/v1/resource-monitor/live', route => live(route, ++calls.live))
  await page.goto('/?view=resources&token=browser-admin-token')
  const panel = page.getByRole('region', { name: '资源监视器', exact: true })
  await expect(panel).toContainText('1.20 GHz')
  expect(calls).toEqual({ full: 1, live: 0 })
  return { panel, calls }
}
async function visibility(page: Page, visible: boolean) {
  await page.evaluate(visible => {
    Object.defineProperty(document, 'hidden', { configurable: true, value: !visible })
    document.dispatchEvent(new Event('visibilitychange'))
  }, visible)
}

test('only readings update in the foreground, expire on pause and resume without another inventory', async ({ page }) => {
  const { panel, calls } = await resources(page, (route, n) => route.fulfill({ json: reading(10 + n, 2000 + n * 100, 100, 256) }))
  const cpu = panel.getByRole('meter', { name: 'CPU 使用率' })
  await expect(cpu).toHaveAttribute('value', '20')
  await panel.getByRole('button', { name: '硬件详情' }).click()
  await page.clock.fastForward(3000)
  await expect(panel).toContainText('2.10 GHz')
  await expect(cpu).toHaveAttribute('value', '0')
  await expect(panel).toContainText('11 W')
  await expect(panel).toContainText('256 MiB / 1.0 GiB')
  await expect(panel.getByRole('button', { name: '收起详情' })).toBeVisible()
  expect(await panel.evaluate(el => el.scrollWidth <= el.clientWidth + 1)).toBe(true)
  await panel.getByRole('button', { name: '暂停更新' }).click()
  await page.clock.fastForward(16000)
  await expect(panel).not.toContainText('2.10 GHz')
  await expect(cpu).toHaveCount(0)
  await expect(panel).toContainText('数据过期')
  expect(calls.live).toBe(1)
  await panel.getByRole('button', { name: '继续更新' }).click()
  await expect(panel).toContainText('2.20 GHz')
  await visibility(page, false)
  await page.clock.fastForward(30000)
  expect(calls.live).toBe(2)
  await visibility(page, true)
  await expect(panel).toContainText('2.30 GHz')
  await expect(panel).toContainText('job-1')
  expect(calls).toEqual({ full: 1, live: 3 })
})

test('temporary failures back off, permissions clear the entire inventory and stop updates', async ({ page }) => {
  const { panel, calls } = await resources(page, (route, n) => n === 2
    ? route.fulfill({ json: reading(24, 3150) }) : route.fulfill({ status: n === 1 ? 503 : 403 }))
  await page.clock.fastForward(3000)
  await expect(panel).toContainText('更新中断')
  await page.clock.fastForward(9000)
  expect(calls.live).toBe(1)
  await page.clock.fastForward(1000)
  await expect(panel).toContainText('3.15 GHz')
  await expect(panel).not.toContainText('更新中断')
  await page.clock.fastForward(3000)
  await expect(panel.getByRole('alert')).toContainText('权限已变化')
  await expect(panel).not.toContainText('job-1')
  await expect(panel).not.toContainText('Fixture CPU')
  await page.clock.fastForward(30000)
  expect(calls).toEqual({ full: 1, live: 3 })
})

test('disabled collectors leave a labelled snapshot, process search and I/O details stay local', async ({ page }) => {
  await page.clock.install()
  let full = 0, live = 0
  await page.route('**/api/v1/resource-monitor', route => {
    full++
    return route.fulfill({ json: {
      captured_at: 1700000000, update_every: 0, cpu_percent: 0, memory_total: 1024, memory_used: 256,
      disks: [{ name: 'disk-demo', read: 2048, write: 0 }], networks: [{ name: 'net-demo', recv: 1024, sent: 0 }],
      processes: [{ name: 'Editor', pid: 42, cpu: 4, memory: 0 }, { name: 'Worker', pid: 25, cpu: 1, memory: 0 }],
    } })
  })
  await page.route('**/api/v1/resource-monitor/live', route => { live++; return route.abort() })
  await page.goto('/?view=resources&token=browser-admin-token')
  const panel = page.getByRole('region', { name: '资源监视器', exact: true })
  await expect(panel.getByText('手动快照')).toHaveCount(2)
  await expect(panel.getByRole('meter', { name: 'CPU 使用率' })).toHaveAttribute('value', '0')
  await expect(panel.getByRole('button', { name: '暂停更新' })).toHaveCount(0)
  await expect(panel.getByText('disk-demo')).toBeHidden()
  for (const label of ['磁盘', '网络']) await panel.getByRole('heading', { name: label, exact: true }).click()
  await expect(panel.getByText('disk-demo')).toBeVisible()
  await expect(panel.getByText('net-demo')).toBeVisible()
  const search = panel.getByRole('searchbox', { name: '筛选进程名称或 PID' })
  await search.fill('edit')
  await expect(panel).toContainText('Editor')
  await expect(panel).not.toContainText('Worker')
  await search.fill('25')
  await expect(panel).not.toContainText('Editor')
  await expect(panel).toContainText('Worker')
  await search.fill('not-found')
  await expect(panel.getByRole('status')).toContainText('没有匹配')
  await search.clear()
  await expect(panel).toContainText('Editor')
  await page.clock.fastForward(60000)
  expect({ full, live }).toEqual({ full: 1, live: 0 })
})

test('independent CPU and RSS rankings share one snapshot and keep rank numbers through search', async ({ page }) => {
  let full = 0
  await page.route('**/api/v1/resource-monitor', route => {
    full++
    return route.fulfill({ json: {
      captured_at: 1700000000 + full, update_every: 0, cpu_percent: 0, memory_total: 1024 ** 3, memory_used: 0,
      disks: [], networks: [],
      processes: [
        { name: 'Compiler', pid: 12, cpu: 135, memory: 0, memory_unavailable: true },
        { name: 'Shared', pid: 34, cpu: 40, memory: 256 * 1024 ** 2 },
      ],
      memory_pids: [56, 34, 78],
      memory_only: [
        { name: 'Cache-' + full, pid: 56, cpu: 0, cpu_unavailable: true, memory: 512 * 1024 ** 2 },
        { name: 'Idle', pid: 78, cpu: 0, memory: 4096 },
      ],
    } })
  })
  await page.goto('/?view=resources&token=browser-admin-token')
  const panel = page.getByRole('region', { name: '进程排名' })
  const rows = panel.getByRole('listitem')
  const search = panel.getByRole('searchbox')
  await expect(rows).toHaveCount(2)
  await expect(rows.first()).toContainText('135.0%')
  await expect(rows.first()).toContainText('—')
  await search.fill('cache')
  await panel.getByRole('button', { name: '查看内存排名中的匹配项' }).click()
  await expect(rows).toHaveCount(1)
  await expect(rows.first()).toContainText('Cache-1')
  await expect(rows.first()).toContainText('50.0%')
  await expect(rows.first()).toContainText('—')
  await search.fill('78')
  await expect(rows.first()).toContainText('0.0%')
  await expect(rows.first()).toContainText('<0.1%')
  await expect(rows.first()).toHaveText(/^3\s*Idle/)
  await search.clear()
  await expect(rows).toHaveCount(3)
  await expect(rows.nth(1)).toContainText('Shared')
  await expect(rows.nth(1)).toContainText('25.0%')
  expect(await panel.evaluate(el => el.scrollWidth <= el.clientWidth + 1)).toBe(true)
  expect(full).toBe(1)
  await search.fill('56')
  await page.getByRole('region', { name: '资源监视器', exact: true }).getByRole('button', { name: '刷新', exact: true }).click()
  await expect(rows.first()).toContainText('Cache-2')
  await expect(search).toHaveValue('56')
  await panel.getByRole('button', { name: 'CPU 排名', exact: true }).click()
  await expect(panel.getByRole('status')).toContainText('没有匹配')
  expect(full).toBe(2)
})

test('I/O rates follow expanded groups, expire separately and share one poll without refreshing counters', async ({ page }) => {
  const pausedAt = new Date()
  await page.clock.install({ time: new Date(pausedAt.getTime() - 60_000) })
  await page.clock.pauseAt(pausedAt)
  const requests: string[] = []
  let full = 0
  await page.route('**/api/v1/resource-monitor', route => {
    full++
    return route.fulfill({ json: {
      captured_at: 1700000000, update_every: 0, cpu_percent: 3, memory_total: 1024, memory_used: 256,
      disks: [{ name: 'disk0', read: 3072, write: 4096, has_rate: true }, { name: 'disk1', read: 0, write: 0, has_rate: true }],
      networks: [{ name: 'port.12', recv: 8192, sent: 1, has_rate: true }, { name: 'lo', recv: 16, sent: 0 }],
      processes: [{ name: 'job-' + full, pid: 1, cpu: 1, memory: 0 }],
    } })
  })
  await page.route('**/api/v1/resource-monitor/live*', route => {
    const group = new URL(route.request().url()).searchParams.get('io') ?? ''
    requests.push(group)
    const at = 1700000000 + requests.length
    return route.fulfill({ json: {
      captured_at: at, update_every: 1, readings: {
        ...(group === 'net' ? {} : {
          'disk.disk0': { at, values: { reads: 2, writes: -0.5 } },
          'disk.disk1': { at, values: { reads: 0 } },
        }),
        ...(group === 'disk' ? {} : {
          'net.port.12': { at, update_every: 30, values: { received: 8.192, sent: -16.384 } },
        }),
      },
    } })
  })
  await page.goto('/?view=resources&token=browser-admin-token')
  const panel = page.getByRole('region', { name: '资源监视器', exact: true })
  const disk = panel.getByRole('heading', { name: '磁盘', exact: true })
  const net = panel.getByRole('heading', { name: '网络', exact: true })
  await expect(panel).toContainText('job-1')
  await page.clock.fastForward(6000)
  expect(requests).toEqual([])
  await disk.click()
  await expect(panel).toContainText('读取 2.0 KiB/s')
  await expect(panel).toContainText('写入 512 B/s')
  await expect(panel).toContainText('累计 3.0 KiB')
  const idle = panel.getByRole('listitem').filter({ hasText: 'disk1' })
  await expect(idle).toContainText('读取 0 B/s')
  await expect(idle).toContainText('写入 —')
  await panel.getByLabel('只看有传输的磁盘').check()
  await expect(idle).toHaveCount(0)
  await net.click()
  await expect(panel).toContainText('接收 1.0 KiB/s')
  await expect(panel).toContainText('发送 2.0 KiB/s')
  await expect(panel.getByRole('listitem').filter({ hasText: 'lo' })).toContainText('仅累计量')
  expect(await panel.evaluate(el => el.scrollWidth <= el.clientWidth + 1)).toBe(true)
  await page.clock.fastForward(3000)
  await expect.poll(() => requests).toEqual(['disk', 'both', 'both'])
  await panel.getByRole('button', { name: '暂停更新' }).click()
  await page.clock.fastForward(16000)
  await expect(panel).not.toContainText('写入 512 B/s')
  await expect(panel).toContainText('没有速率大于零')
  await panel.getByLabel('只看有传输的磁盘').uncheck()
  await expect(panel).toContainText('数据过期')
  await expect(panel).toContainText('发送 2.0 KiB/s')
  await disk.click()
  await panel.getByRole('button', { name: '继续更新' }).click()
  await expect.poll(() => requests).toEqual(['disk', 'both', 'both', 'net'])
  await net.click()
  await expect(panel.getByRole('button', { name: '暂停更新' })).toHaveCount(0)
  await page.clock.fastForward(30000)
  expect(requests).toHaveLength(4)
  expect(full).toBe(1)
})

test('collapsing I/O cancels its request and a collector shutdown stops the remaining timer', async ({ page }) => {
  const pausedAt = new Date()
  await page.clock.install({ time: new Date(pausedAt.getTime() - 60_000) })
  await page.clock.pauseAt(pausedAt)
  let release!: () => void
  const pending = new Promise<void>(resolve => { release = resolve })
  const requests: string[] = []
  await page.route('**/api/v1/resource-monitor', route => route.fulfill({ json: {
    ...reading(1, 2400), memory_total: 2 ** 30, processes: [], disks: [],
    networks: [{ name: 'en0', recv: 123, sent: 0, has_rate: true }],
  } }))
  await page.route('**/api/v1/resource-monitor/live*', async route => {
    const group = new URL(route.request().url()).searchParams.get('io') ?? ''
    requests.push(group)
    if (group) {
      await pending
      return route.fulfill({ json: reading(2, 4400) })
    }
    return route.fulfill({ json: { captured_at: 1700000010, update_every: 0 } })
  })
  await page.goto('/?view=resources&token=browser-admin-token')
  const panel = page.getByRole('region', { name: '资源监视器', exact: true })
  const net = panel.getByRole('heading', { name: '网络', exact: true })
  const cancelled = page.waitForEvent('requestfailed', r => r.url().endsWith('/live?io=net'))
  await net.click()
  await expect.poll(() => requests).toEqual(['net'])
  await net.click()
  await cancelled
  release()
  expect(requests).toEqual(['net'])
  await expect(panel).toContainText('2.40 GHz')
  await page.clock.fastForward(3000)
  await expect(panel).toContainText('当前没有自动更新的读数')
  await page.clock.fastForward(30000)
  expect(requests).toEqual(['net', ''])
})

test('a missing CPU row and expired clock never borrow current values from another sensor', async ({ page }) => {
  const { panel } = await resources(page, route => route.fulfill({ json: {
    captured_at: 1700000040, update_every: 1, readings: {
      'hardware.cpu_frequency': { at: 1700000010, values: { average: 3150 } },
      'hardware.power': { at: 1700000040, values: { system: 68 } },
      'system.cpu': { at: 1700000040 },
      'system.ram': { at: 1700000010, update_every: 60, values: { used: 0 } },
    },
  } }))
  await page.clock.fastForward(3000)
  await expect(panel).toContainText('68 W')
  await expect(panel).not.toContainText('3.15 GHz')
  await expect(panel).toContainText('部分过期')
  await expect(panel.getByRole('meter', { name: 'CPU 使用率' })).toHaveCount(0)
  await expect(panel.getByRole('meter', { name: '内存使用率' })).toHaveAttribute('value', '0')
})

test('manual refresh cancels an older live request and a session change clears the new snapshot', async ({ page }) => {
  let release!: () => void
  const pending = new Promise<void>(resolve => { release = resolve })
  const { panel, calls } = await resources(page, async route => {
    await pending
    await route.fulfill({ json: reading(13, 4100) })
  })
  const cancelled = page.waitForEvent('requestfailed', r => r.url().endsWith('/resource-monitor/live'))
  await page.clock.fastForward(3000)
  await expect.poll(() => calls.live).toBe(1)
  await panel.getByRole('button', { name: '刷新', exact: true }).click()
  await expect(panel).toContainText('2.40 GHz')
  release()
  await cancelled
  await expect(panel).toContainText('job-2')
  await expect(panel).not.toContainText('4.10 GHz')
  await page.evaluate(() => {
    sessionStorage.removeItem('monitor.token')
    window.dispatchEvent(new StorageEvent('storage', { key: 'monitor.token', storageArea: sessionStorage }))
  })
  await expect(page.getByText('Fixture CPU')).toHaveCount(0)
  await expect(page.getByText('job-2', { exact: false })).toHaveCount(0)
  await page.clock.fastForward(16000)
  expect(calls).toEqual({ full: 2, live: 1 })
})
