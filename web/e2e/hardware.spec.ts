import { expect, test, type Page, type WebSocketRoute } from '@playwright/test'

const reader = 'browser-test-token'
const auth = { Authorization: 'Bearer ' + reader }
const clock = 'hardware.cpu_frequency'
const power = 'hardware.power'
const ram = { slot: 'CHANNEL-A', type: 'DDR5', bytes: 16 * 2 ** 30, configured_mt: 4800, rated_mt: 5600 }
const cpu = 'Fixture 8750'
const inventory = { machine: 'Workstation-Q', cpu_model: cpu, logical_cpus: 12, physical_cores: 6,
  memory_bytes: ram.bytes, modules: [ram], base_mhz: 2600, max_mhz: 4500, memory_source: 'SMBIOS' }
const at = () => Math.floor(Date.now() / 1000)
const readings = () => ({
  [clock]: { at: at(), source: 'scaling_cur_freq', values: { average: 2160, min: 1590, max: 2590 } },
  [power]: { at: at(), source: 'powercap', values: { system: 76.8, package: 34.5, dram: 3.5 } },
})
const remote = { id: 'lab-1', hostname: 'East', os: 'linux', arch: 'amd64', update_every: 1, status: 'live', local: false,
  version: 'test', charts_count: 2, first_seen: 1, last_seen: 100, alarms: { warning: 0, critical: 0 }, hardware: inventory }
const offline = { ...remote, id: 'lab-2', hostname: 'West', status: 'offline', hardware: { cpu_model: 'Idle 1000' } }
const legacy = { ...remote, id: 'legacy', hostname: 'Legacy', hardware: undefined }
const nodes = () => [{ ...remote, readings: readings() }, { ...offline, readings: readings() }, legacy]

async function selectNode(page: Page, label: string) {
  await page.getByTitle('节点', { exact: true }).click()
  await page.getByRole('option').filter({ hasText: label }).click()
  await expect(page.locator('.node-select-btn')).toContainText(label)
}
async function noOverflow(page: Page) {
  // Live updates can remove the hardware summary between two locator reads.
  const layout = await page.locator('.hw:visible, .pane:visible, .utility:visible, .core-table:visible')
    .evaluateAll(nodes => ({
      pageOverflow: document.documentElement.scrollWidth - window.innerWidth,
      count: nodes.length,
      overflow: nodes.filter(node => node.scrollWidth > node.clientWidth + 1).map(node => node.className),
    }))
  expect(layout.count).toBeGreaterThan(0)
  expect(layout.pageOverflow).toBeLessThanOrEqual(1)
  expect(layout.overflow).toEqual([])
}

test('hardware inventory follows the actual local agent into the operations resource view', async ({ page, request }) => {
  const info = await (await request.get('/api/v1/info', { headers: auth })).json()
  expect(info.host.hardware.logical_cpus).toBeGreaterThan(0)
  expect(info.host.hardware.memory_bytes).toBeGreaterThan(0)
  const nodes = await (await request.get('/api/v1/nodes', { headers: auth })).json()
  expect(nodes.nodes[0].hardware).toEqual(info.host.hardware)
  await page.goto('/?token=' + reader)
  await page.getByRole('tab', { name: '主机资源', exact: true }).click()
  const hardware = page.getByRole('region', { name: '主机硬件' })
  await expect(hardware).toContainText(info.host.hardware.logical_cpus + ' 线程')
  if (info.host.hardware.cpu_model) {
    await expect(hardware).toContainText(info.host.hardware.cpu_model)
    await page.getByLabel('搜索主机或问题').fill('no-hardware-match-999')
    await expect(hardware).toHaveCount(0)
    await page.getByLabel('搜索主机或问题').fill(info.host.hardware.cpu_model)
    await expect(hardware).toContainText(info.host.hardware.cpu_model)
  }
  await hardware.getByRole('button', { name: '硬件详情' }).click()
  await expect(hardware).toContainText('传感器来源')
  await noOverflow(page)
})

test('hardware respects node selection, live samples, stale clocks, offline and old agents', async ({ page }, info) => {
  let socket: WebSocketRoute | undefined
  await page.clock.install()
  await page.routeWebSocket('**/api/v1/live*', ws => { socket = ws })
  await page.route('**/api/v1/info*', async route => {
    const response = await route.fetch()
    const data = await response.json()
    await route.fulfill({ json: { ...data, mode: 'hub', host: { ...data.host, hardware: { cpu_model: 'LOCAL-ONLY' } }, readings: {} } })
  })
  await page.route('**/api/v1/nodes*', route => route.fulfill({ json: { nodes: nodes() } }))
  await page.route('**/api/v1/charts*', route => route.fulfill({ json: { charts: {} } }))
  await page.goto('/?view=charts&node=lab-1&token=' + reader)
  const panel = page.getByRole('region', { name: '主机硬件' })
  await expect(panel).toContainText(cpu)
  await expect(panel).not.toContainText('LOCAL-ONLY')
  await expect(panel).toContainText('2.16 GHz')
  await expect(panel).toContainText('16 GiB')
  await expect(panel).toContainText('配置 4800 MT/s')
  await expect(panel).toContainText('整机功率')
  await expect(panel).toContainText('76.8 W')
  await expect(panel).toContainText('实时')
  const send = (node: string, t: number, average: number) => socket!.send(JSON.stringify({ node, chart: clock, t, v: { average } }))
  await expect.poll(() => !!socket).toBe(true)
  const stamp = await page.evaluate(() => Math.floor(Date.now() / 1000))
  send('lab-1', stamp + 1, 3490)
  await expect(panel).toContainText('3.49 GHz')
  send('lab-1', stamp, 1000)
  send('lab-2', stamp + 2, 4200)
  await panel.getByRole('button', { name: '硬件详情' }).click()
  await expect(panel).toContainText('3490 MHz')
  await expect(panel).toContainText('CHANNEL-A')
  await expect(panel).toContainText('额定 5600 MT/s')
  await expect(panel).toContainText('3.5 W')
  await expect(panel).toContainText('scaling_cur_freq')
  await expect(panel).toContainText('不能直接相加')
  await noOverflow(page)
  if (info.project.name === 'mobile') {
    await page.setViewportSize({ width: 320, height: 680 })
    await noOverflow(page)
  }
  await page.clock.fastForward(20000)
  await expect(panel).toContainText('数据过期')
  await expect(panel).not.toContainText('3.49 GHz')
  await expect(panel).not.toContainText('76.8 W')
  // A pinned history window must not push its first chart below a live host summary.
  const timeline = page.getByRole('region', { name: '统一查看时间' })
  await timeline.getByRole('button', { name: '冻结整个看板', exact: true }).click()
  await expect(panel).toHaveCount(0)
  await timeline.getByRole('button', { name: '整个看板返回实时', exact: true }).click()
  await expect(panel).toContainText(cpu)
  await selectNode(page, 'West')
  await expect(panel).toContainText('Idle 1000')
  await expect(panel).toContainText('已离线')
  await expect(panel).not.toContainText('2.16 GHz')
  await expect(panel).not.toContainText('4800 MT/s')
  await selectNode(page, 'Legacy')
  await expect(panel).toHaveCount(0)
})

test('per-core frequency details follow the latest row and keep a gap visible', async ({ page }) => {
  const id = 'hardware.core_frequency'
  const ids = ['cpu0', 'cpu10', 'cpu2']
  const timestamp = at()
  await page.routeWebSocket('**/api/v1/live*', () => {})
  await page.route('**/api/v1/charts*', route => route.fulfill({ json: { charts: {
    [id]: { id, context: id, title: 'CPU frequency by core', family: 'hardware', units: 'MHz', chart_type: 'line',
      update_every: 1, priority: 1, last_entry: timestamp, dimensions: ids.map(key => ({ id: key, name: key })) },
  } } }))
  await page.route('**/api/v1/data?*', route => route.fulfill({ json: {
    id, units: 'MHz', dimension_ids: ids, result: { data: [[timestamp - 1, 2300, 2600, 2050], [timestamp, 2650, 2700, null]] },
  } }))
  await page.goto('/?view=charts&token=' + reader)
  await page.getByRole('searchbox', { name: '筛选图表' }).fill('分核')
  await expect(page.locator('.card')).toHaveCount(1)
  await page.locator('.card').first().scrollIntoViewIfNeeded()
  await page.locator('.core-table summary').click()
  const cells = page.locator('.core-row')
  await expect(cells).toHaveCount(3)
  await expect(cells.nth(0)).toContainText('2650 MHz')
  await expect(cells.nth(1)).toContainText('CPU 2')
  await expect(cells.nth(1)).toContainText('缺失')
  await expect(cells.nth(2)).toContainText('2700 MHz')
  await noOverflow(page)
})

test('my computer filters registered hosts by hardware and state in both layouts', async ({ page, request, baseURL }) => {
  const admin = 'browser-admin-token'
  const response = await request.post('/api/v1/plugins/cloud-desktop', {
    headers: { Authorization: 'Bearer ' + admin, Origin: baseURL! }, data: { enabled: true },
  })
  expect(response.ok()).toBe(true)
  await page.route('**/api/v1/nodes*', route => route.fulfill({ json: { nodes: nodes() } }))
  await page.goto('/?view=files&token=' + admin)
  const shortcuts = page.getByRole('region', { name: '桌面快捷方式' })
  await shortcuts.getByRole('button', { name: '我的电脑' }).click()
  const cards = page.locator('.item.host')
  await expect(cards).toHaveCount(3)
  await expect(cards.filter({ hasText: 'West' })).toBeDisabled()
  const search = page.getByRole('textbox', { name: '搜索' })
  await search.fill('ddr5 8750 4800')
  await expect(cards).toHaveCount(1)
  await expect(cards).toContainText('16 GiB')
  await page.getByRole('button', { name: '列表视图' }).click()
  await noOverflow(page)
  await page.getByRole('button', { name: /^离线或过期/ }).click()
  await expect(cards).toHaveCount(0)
  await page.getByRole('button', { name: '清除主机筛选' }).click()
  await expect(search).toHaveValue('')
  await expect(cards).toHaveCount(3)
  await page.getByRole('button', { name: /^在线 2/ }).click()
  await expect(cards).toHaveCount(2)
  await page.getByRole('button', { name: '图标视图' }).click()
  await noOverflow(page)
  await page.getByRole('button', { name: '最小化窗口' }).click()
  await shortcuts.getByRole('button', { name: '主机信息' }).click()
  const panel = page.locator('.host-info').filter({ hasText: 'East' })
  await panel.getByRole('button', { name: '硬件详情' }).click()
  await expect(panel).toContainText('额定 5600 MT/s')
  await expect(page.locator('.host-info').filter({ hasText: 'West' })).not.toContainText('76.8 W')
  await noOverflow(page)
})
