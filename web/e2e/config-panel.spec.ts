import { openTools } from './mobile-navigation'
import { expect, test } from '@playwright/test'
import type { Page } from '@playwright/test'

const toolbarButton = 'button[title="配置：本机与节点"]'

type FixtureOpts = {
  mode?: 'standalone' | 'hub'
  role?: 'admin' | 'viewer'
  managePut?: number
  push?: { pushed: boolean; online: boolean }
  apply?: { rev: number; state: 'applied' | 'rejected' | 'deferred'; error?: string; at: number }
}

/** Fully mocked dashboard: the panel under test never reaches a real backend. */
async function fixture(page: Page, opts: FixtureOpts = {}) {
  await page.route('**/api/v1/info', route => route.fulfill({ json: {
    version: 'test', mode: opts.mode ?? 'standalone', uptime: 10, charts_count: 0, metrics_count: 0,
    host: { id: 'hub', hostname: 'hub-local', os: 'linux', arch: 'amd64', labels: {}, update_every: 1 },
    collectors: [], alarms: null, user: { name: 'admin', role: opts.role ?? 'admin' },
  } }))
  await page.route('**/api/v1/charts*', route => route.fulfill({ json: { charts: {} } }))

  let manage = { path: '/etc/monitor/monitor.yaml', yaml: 'hostname: hub\n', updated: 100, size: 16 }
  const managePuts: Array<Record<string, unknown>> = []
  await page.route('**/api/v1/manage/config', async route => {
    if (route.request().method() === 'GET') return route.fulfill({ json: manage })
    const body = route.request().postDataJSON() as { yaml: string }
    managePuts.push(body as Record<string, unknown>)
    if (opts.managePut === 409) {
      manage = { ...manage, yaml: 'hostname: elsewhere\n', updated: 200 }
      return route.fulfill({ status: 409, json: { error: 'modified elsewhere' } })
    }
    if (opts.managePut === 400) return route.fulfill({ status: 400, json: { error: 'bad yaml: unknown field' } })
    manage = { ...manage, yaml: body.yaml, updated: manage.updated + 1 }
    return route.fulfill({ json: manage })
  })

  let restarts = 0
  await page.route('**/api/v1/manage/restart', route => { restarts++; return route.fulfill({ json: { ok: true } }) })

  let node: Record<string, unknown> = {}
  const nodePuts: Array<Record<string, unknown>> = []
  const nodeQueries: string[] = []
  if (opts.mode === 'hub') {
    await page.route('**/api/v1/nodes*', route => route.fulfill({ json: { now: 5000, nodes: [
      { id: '', hostname: 'hub-local', os: 'linux', arch: 'amd64', version: 'test', local: true, status: 'live', first_seen: 1, last_seen: 2, charts_count: 1, alarms: {} },
      { id: 'agent-1', hostname: 'agent-one', os: 'linux', arch: 'amd64', version: 'test', local: false, status: 'live', first_seen: 1, last_seen: 2, charts_count: 1, alarms: {} },
    ] } }))
    node = {
      node_id: 'agent-1', yaml: 'hostname: agent\n', reported: 'hostname: agent-reported\n', updated: 50,
      report_at: 4000, online: opts.push ? opts.push.online : true, pending: opts.push ? !opts.push.pushed : false,
      ...(opts.apply ? { apply: opts.apply } : {}),
    }
    await page.route('**/api/v1/hub/config*', async route => {
      nodeQueries.push(new URL(route.request().url()).searchParams.get('node') ?? '')
      if (route.request().method() === 'GET') return route.fulfill({ json: node })
      const body = route.request().postDataJSON() as Record<string, unknown>
      nodePuts.push(body)
      node = { ...node, yaml: body.yaml, updated: (node.updated as number) + 1, ...(opts.push ?? {}) }
      return route.fulfill({ json: { ...node, ...(opts.push ?? {}) } })
    })
  }
  return {
    managePuts, nodePuts, nodeQueries,
    updateNode: (patch: Record<string, unknown>) => { node = { ...node, ...patch } },
    restarted: () => restarts,
    panel: page.getByRole('region', { name: '配置管理' }),
  }
}

async function open(page: Page, opts: FixtureOpts = {}) {
  const f = await fixture(page, opts)
  await page.goto('/?view=charts&token=browser-test-token')
  await openTools(page, '系统与设备')
  await page.locator(toolbarButton).click()
  await expect(f.panel).toBeVisible()
  return f
}

test('local config loads, saves with concurrency token and hides the node tab on standalone', async ({ page }) => {
  const f = await open(page)
  await expect(f.panel).toContainText('/etc/monitor/monitor.yaml')
  const area = f.panel.getByLabel('本机配置内容')
  await expect(area).toHaveValue('hostname: hub\n')
  await expect(f.panel.getByRole('button', { name: '节点配置' })).toHaveCount(0)
  await area.fill('hostname: edited\n')
  await f.panel.getByRole('button', { name: '保存本机配置' }).click()
  await expect(f.panel.getByRole('status')).toContainText('配置已保存并校验通过')
  expect(f.managePuts).toEqual([{ yaml: 'hostname: edited\n', if_updated: 100 }])
})

test('a 409 preserves the draft until the user explicitly reloads', async ({ page }) => {
  const f = await open(page, { managePut: 409 })
  const area = f.panel.getByLabel('本机配置内容')
  await expect(area).toHaveValue('hostname: hub\n')
  await area.fill('hostname: mine\n')
  await f.panel.getByRole('button', { name: '保存本机配置' }).click()
  await expect(f.panel.getByRole('alert')).toContainText('草稿已保留')
  await expect(area).toHaveValue('hostname: mine\n')
  await expect(f.panel.getByRole('button', { name: '保存本机配置' })).toBeDisabled()
  await f.panel.getByText('查看最新已保存配置', { exact: true }).click()
  await expect(f.panel.locator('pre')).toContainText('hostname: elsewhere')
  page.once('dialog', d => d.dismiss())
  await f.panel.getByRole('button', { name: '载入最新本机配置' }).click()
  await expect(area).toHaveValue('hostname: mine\n')
  page.once('dialog', d => d.accept())
  await f.panel.getByRole('button', { name: '载入最新本机配置' }).click()
  await expect(area).toHaveValue('hostname: elsewhere\n')
  await expect(f.panel.getByRole('button', { name: '保存本机配置' })).toBeEnabled()
})

test('a 400 keeps the draft and shows the server reason', async ({ page }) => {
  const f = await open(page, { managePut: 400 })
  const area = f.panel.getByLabel('本机配置内容')
  await area.fill('hostname: broken\n')
  await f.panel.getByRole('button', { name: '保存本机配置' }).click()
  await expect(f.panel.getByRole('alert')).toContainText('配置无效，未保存：bad yaml: unknown field')
  await expect(area).toHaveValue('hostname: broken\n')
})

test('restart posts only after confirmation', async ({ page }) => {
  const f = await open(page)
  const messages: string[] = []
  page.on('dialog', dialog => {
    messages.push(dialog.message())
    void (messages.length === 1 ? dialog.dismiss() : dialog.accept())
  })
  const button = f.panel.getByRole('button', { name: '重启服务' })
  await button.click()
  expect(messages[0]).toContain('服务将自动重新启动')
  expect(f.restarted()).toBe(0)
  await button.click()
  expect(f.restarted()).toBe(1)
  await expect(f.panel.getByRole('status')).toContainText('重启指令已发出')
})

test('node tab lists remote nodes only and pushes config to online agents', async ({ page }) => {
  const f = await open(page, { mode: 'hub', push: { pushed: true, online: true }, apply: { rev: 1, state: 'rejected', error: 'invalid stream key', at: 4500 } })
  await f.panel.getByRole('button', { name: '节点配置' }).click()
  const select = f.panel.getByLabel('选择节点')
  await expect.poll(async () => await select.locator('option').allTextContents()).toEqual(['选择节点', 'agent-one'])
  await select.selectOption('agent-1')
  const area = f.panel.getByLabel('节点配置内容')
  await expect(area).toHaveValue('hostname: agent\n')
  await expect(f.panel.getByRole('alert')).toContainText('节点拒绝应用：invalid stream key')
  await expect(f.panel).toContainText('在线')
  await area.fill('hostname: agent-new\n')
  await f.panel.getByRole('button', { name: '保存并下发节点配置' }).click()
  await expect(f.panel.getByRole('status')).toContainText('已校验并推送给节点')
  expect(f.nodePuts).toEqual([{ node_id: 'agent-1', yaml: 'hostname: agent-new\n', if_updated: 50 }])
  expect(f.nodeQueries.length).toBeGreaterThan(0)
  expect(f.nodeQueries.every(q => q === 'agent-1')).toBe(true)
})

test('node tab queues the config for offline nodes', async ({ page }) => {
  const f = await open(page, { mode: 'hub', push: { pushed: false, online: false } })
  await f.panel.getByRole('button', { name: '节点配置' }).click()
  await f.panel.getByLabel('选择节点').selectOption('agent-1')
  await expect(f.panel).toContainText('离线')
  await expect(f.panel).toContainText('待应用')
  await f.panel.getByLabel('节点配置内容').fill('hostname: queued\n')
  await f.panel.getByRole('button', { name: '保存并下发节点配置' }).click()
  await expect(f.panel.getByRole('status')).toContainText('已保存，节点上线后自动下发')
})

test('non-admin cannot open the credential-bearing config editor', async ({ page }) => {
  const f = await fixture(page, { role: 'viewer' })
  await page.goto('/?view=charts&token=browser-viewer-token')
  await expect(page.locator('header')).toBeVisible()
  await expect(page.locator(toolbarButton)).toHaveCount(0)
  await expect(f.panel).toHaveCount(0)
})


test('node polling preserves the draft revision and requires review after another admin saves', async ({ page }) => {
  await page.clock.install()
  const f = await open(page, { mode: 'hub' })
  await f.panel.getByRole('button', { name: '节点配置' }).click()
  await f.panel.getByLabel('选择节点').selectOption('agent-1')
  const area = f.panel.getByLabel('节点配置内容')
  await expect(area).toHaveValue('hostname: agent\n')
  await area.fill('hostname: mine\n')
  f.updateNode({ yaml: 'hostname: elsewhere\n', updated: 51 })
  await page.clock.runFor(10050)
  await expect(f.panel.getByRole('status')).toContainText('草稿已保留')
  await expect(area).toHaveValue('hostname: mine\n')
  await expect(f.panel.getByRole('button', { name: '保存并下发节点配置' })).toBeDisabled()
  expect(f.nodePuts).toHaveLength(0)
  page.once('dialog', d => d.accept())
  await f.panel.getByRole('button', { name: '载入最新节点配置' }).click()
  await expect(area).toHaveValue('hostname: elsewhere\n')
  await area.fill('hostname: reviewed\n')
  await f.panel.getByRole('button', { name: '保存并下发节点配置' }).click()
  await expect.poll(() => f.nodePuts).toEqual([{ node_id: 'agent-1', yaml: 'hostname: reviewed\n', if_updated: 51 }])
  await expect(area).toHaveValue('hostname: reviewed\n')
})

test('closing the panel aborts an unfinished node config read', async ({ page }) => {
  const f = await open(page, { mode: 'hub' })
  let started = false, aborted = false
  let release!: () => void
  const held = new Promise<void>(resolve => { release = resolve })
  page.on('requestfailed', request => { if (request.url().includes('/api/v1/hub/config')) aborted = true })
  await page.route('**/api/v1/hub/config*', async route => {
    started = true
    await held
    await route.fulfill({ json: { node_id: 'agent-1', yaml: 'hostname: late', updated: 50 } }).catch(() => {})
  })
  try {
    await f.panel.getByRole('button', { name: '节点配置' }).click()
    await f.panel.getByLabel('选择节点').selectOption('agent-1')
    await expect.poll(() => started).toBe(true)
    await f.panel.getByRole('button', { name: '关闭配置管理' }).click()
    await expect(f.panel).toHaveCount(0)
    await expect.poll(() => aborted).toBe(true)
  } finally { release() }
})

test('node polling does not cancel an explicit reload in progress', async ({ page }) => {
  await page.clock.install()
  const f = await open(page, { mode: 'hub' })
  await f.panel.getByRole('button', { name: '节点配置' }).click()
  await f.panel.getByLabel('选择节点').selectOption('agent-1')
  const area = f.panel.getByLabel('节点配置内容')
  await expect(area).toHaveValue('hostname: agent\n')
  let reads = 0
  let release!: () => void
  const held = new Promise<void>(resolve => { release = resolve })
  await page.route('**/api/v1/hub/config*', async route => {
    reads++
    await held
    await route.fulfill({ json: { node_id: 'agent-1', yaml: 'hostname: latest\n', updated: 51 } }).catch(() => {})
  })
  try {
    await f.panel.getByRole('button', { name: '载入最新节点配置' }).click()
    await expect.poll(() => reads).toBe(1)
    await expect(area).toHaveAttribute('readonly', '')
    await page.clock.runFor(10050)
    expect(reads).toBe(1)
    await expect(area).toHaveAttribute('readonly', '')
  } finally { release() }
  await expect(area).toHaveValue('hostname: latest\n')
  await expect(area).toBeEditable()
})


test('toolbar close keeps unsaved config unless the user confirms', async ({ page }) => {
  const f = await open(page)
  const area = f.panel.getByLabel('本机配置内容')
  await area.fill('hostname: unsaved\n')
  page.once('dialog', d => d.dismiss())
  await openTools(page, '系统与设备')
  await page.locator(toolbarButton).click()
  await expect(area).toHaveValue('hostname: unsaved\n')
  page.once('dialog', d => d.accept())
  await openTools(page, '系统与设备')
  await page.locator(toolbarButton).click()
  await expect(f.panel).toHaveCount(0)
  expect(f.managePuts).toHaveLength(0)
})

test('explicit reload locks the draft until the requested copy arrives', async ({ page }) => {
  const f = await open(page)
  const area = f.panel.getByLabel('本机配置内容')
  await area.fill('hostname: old-draft\n')
  let release!: () => void
  const held = new Promise<void>(resolve => { release = resolve })
  await page.route('**/api/v1/manage/config', async route => {
    await held
    await route.fulfill({ json: { path: '/etc/monitor/monitor.yaml', yaml: 'hostname: latest\n', updated: 201, writable: true } })
  })
  try {
    page.once('dialog', d => d.accept())
    await f.panel.getByRole('button', { name: '载入最新本机配置' }).click()
    await expect(area).toHaveAttribute('readonly', '')
    await expect(f.panel.getByRole('button', { name: '保存本机配置' })).toBeDisabled()
  } finally { release() }
  await expect(area).toHaveValue('hostname: latest\n')
  await expect(area).toBeEditable()
})
