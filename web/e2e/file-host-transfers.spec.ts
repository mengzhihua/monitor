import { expect, test } from '@playwright/test'
import { once } from 'node:events'
import { spawn, type ChildProcess } from 'node:child_process'
import { randomBytes } from 'node:crypto'
import { mkdir, mkdtemp, readFile, readdir, rm, writeFile } from 'node:fs/promises'
import { createServer } from 'node:net'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { serveMonitorPath } from './monitor-path'
import type { NodeInfo } from '../src/api/hub/types'

// Separate, short-lived Hub and Agent. No real installation or retained credentials.
test.use({ trace: 'off' })
test.skip(process.platform === 'win32', 'The isolation fixture uses POSIX stop and resume signals.')

async function port() {
  const listener = createServer()
  await new Promise<void>((resolve, reject) => {
    listener.once('error', reject)
    listener.listen(0, '127.0.0.1', resolve)
  })
  const address = listener.address()
  if (!address || typeof address === 'string') throw new Error('Missing loopback address')
  await new Promise<void>((resolve, reject) => listener.close(e => e ? reject(e) : resolve()))
  return address.port
}
async function stop(child: ChildProcess) {
  if (child.exitCode !== null || child.signalCode !== null) return
  const killed = setTimeout(() => child.kill('SIGKILL'), 15000)
  const ended = new Promise(resolve => child.once('exit', resolve))
  child.kill('SIGCONT')
  child.kill('SIGINT')
  try { expect(await ended).toBe(0) } finally { clearTimeout(killed) }
}

test('copy a real folder between hosts, cancel, resume, keep both, navigate and recover after reload', async ({ page }, info) => {
  test.setTimeout(110000)
  const mobile = info.project.name === 'mobile'
  const protocol = mobile ? 'mqtt' : 'stream'
  const root = await mkdtemp(join(tmpdir(), 'monitor-copy-'))
  const children: ChildProcess[] = []
  const token = randomBytes(24).toString('hex')
  const key = randomBytes(24).toString('hex')
  const files = (name: string) => join(root, name, 'files')
  const hubPort = await port()
  const origin = 'http://127.0.0.1:' + hubPort
  const headers = { Authorization: 'Bearer ' + token, Origin: origin }
  async function launch(name: string, endpoint: number, extra: string) {
    const config = join(root, name + '.yaml')
    await writeFile(config, `global:
  hostname: ${name}
web:
  users:
    - name: desktop-test
      token: "${token}"
      role: admin
collectors:
  enabled: [cpu, mem, load]
plugins:
  enabled: false
health:
  enabled: false
${extra}
`, { mode: 0o600 })
    const child = spawn(fileURLToPath(new URL('../../core/bin/monitord', import.meta.url)), [
      '-config', config, '-data-dir', join(root, name), '-listen', '127.0.0.1:' + endpoint,
    ], { stdio: ['ignore', 'ignore', 'pipe'] })
    children.push(child)
    let ready = false
    child.stderr.on('data', data => { if (String(data).includes('web server ready')) ready = true })
    await expect.poll(() => ready, { message: name + ' server becomes ready', timeout: 20000 }).toBe(true)
    return child
  }
  async function api(path: string, body?: object) {
    const response = await fetch(origin + '/api/v1/' + path, {
      method: body ? 'POST' : 'GET', headers, body: body && JSON.stringify(body), signal: AbortSignal.timeout(4000),
    })
    expect(response.status, path).toBe(200)
    return response.json()
  }
  try {
    const source = join(files('archive-hub'), '项目资料')
    const target = join(files('backup-nas'), '接收目录')
    await mkdir(join(source, '空目录'), { recursive: true })
    await mkdir(join(target, '项目资料'), { recursive: true })
    await writeFile(join(target, '项目资料', '原有.txt'), '不得覆盖')
    const content = randomBytes(1100101)
    await writeFile(join(source, '笔记.bin'), content)
    await writeFile(join(files('archive-hub'), '说明.txt'), 'multi selection')
    const launchHub = () => launch('archive-hub', hubPort, `mode: hub\nhub:\n  api_keys: ["${key}"]`)
    const hub = await launchHub()
    const agent = await launch('backup-nas', await port(), `stream:
  enabled: true
  protocol: ${protocol}
  destinations: ["127.0.0.1:${hubPort}"]
  api_key: "${key}"`)
    await api('plugins/cloud-desktop', { enabled: true })
    await expect.poll(async () => {
      const host = (await api('nodes')).nodes.find((node: NodeInfo) => !node.local && node.status === 'live')
      if (!host) return false
      const { result } = await api('data?chart=system.ram&after=-60&points=60&node=' + encodeURIComponent(host.id))
      return result.data.some((row: number[]) => row.slice(1).some(v => Number.isFinite(v) && v > 0))
    }, { timeout: 20000, message: 'positive remote memory samples over ' + protocol }).toBe(true)

    const unexpected: string[] = []
    page.on('pageerror', error => unexpected.push(error.message))
    page.on('request', request => {
      if (/\/files\/(read-chunk|upload|download|move|delete|copy)(?:[?-]|$)/.test(request.url())) {
        unexpected.push(new URL(request.url()).pathname)
      }
    })
    const proxy = mobile ? await serveMonitorPath(page, origin) : undefined
    const browserOrigin = proxy?.origin ?? origin
    await page.addInitScript(({ origin, token }) => {
      if (location.origin === origin) sessionStorage.setItem('monitor.token', token)
    }, { origin: browserOrigin, token })
    if (mobile) await page.setViewportSize({ width: 320, height: 680 })
    await page.goto(browserOrigin + (mobile ? '/mon' : '') + '/?view=files&fileNode=local&file=/')
    const item = (name: string) => page.locator('.pane .item').filter({ hasText: name })
    const button = (name: string) => page.getByRole('button', { name, exact: true })
    const tool = (name: string) => page.locator('.toolbar').getByRole('button', { name, exact: true })
    const center = page.getByRole('region', { name: '传输任务', exact: true })
    const dialog = page.getByRole('dialog', { name: '跨主机复制', exact: true })
    const home = page.getByRole('navigation', { name: '文件路径' }).getByRole('button', { name: '我的电脑' })
    await expect(item('项目资料')).toBeVisible({ timeout: 15000 })
    await item('项目资料').click()
    await item('说明.txt').getByRole('checkbox').click()
    await expect(page.locator('.browser footer')).toContainText('已选 2 项')
    if (mobile) await tool('复制').click()
    else {
      const destination = page.locator('.rail .side-host').filter({ hasText: 'backup-nas' }).first()
      const external = await page.evaluateHandle(() => {
        const data = new DataTransfer()
        data.setData('application/x-monitor-selection', 'copy')
        return data
      })
      await destination.dispatchEvent('drop', { dataTransfer: external })
      await external.dispose()
      await expect(dialog).toHaveCount(0)
      await item('项目资料').dragTo(destination)
      const target = dialog.getByRole('region', { name: '选择目标位置' })
      await expect(target).toContainText('backup-nas')
      await target.getByRole('button', { name: '接收目录' }).click()
      await target.getByRole('button', { name: '选择当前目录' }).click()
      await expect(dialog).toContainText('已选择 2 项')
      await dialog.getByRole('button', { name: '取消' }).click()
      expect(await api('files/transfers', {})).toEqual([])
      await item('项目资料').press('Control+c')
    }
    await home.click()
    await item('backup-nas').click()
    await item('接收目录').click()
    await button('打开 接收目录').click()
    await expect(page.getByRole('textbox', { name: '地址' })).toHaveValue('/接收目录')
    await expect(tool('跨主机粘贴')).toBeEnabled()
    if (mobile) await tool('跨主机粘贴').click()
    else await page.keyboard.press('Control+v')
    await expect(dialog).toContainText('archive-hub')
    await expect(dialog).toContainText('backup-nas')
    await expect(dialog).toContainText('/接收目录')
    await expect(dialog.getByRole('radio', { name: /保留两者/ })).toBeChecked()
    await expect.poll(() => dialog.evaluate(el => el.scrollWidth - el.clientWidth)).toBeLessThanOrEqual(1)
    await page.screenshot({ path: info.outputPath('copy.png'), scale: 'css' })
    // Hold only this isolated destination at preflight to make cancellation deterministic.
    agent.kill('SIGSTOP')
    try {
      await button('开始复制').click()
      await expect(center).toContainText('正在检查')
      await button('取消任务').click()
      await button('确认取消').click()
      await expect(center).toContainText('已取消')
    } finally { agent.kill('SIGCONT') }
    expect(await readdir(target)).toEqual(['项目资料'])
    await button('继续复制').click()
    await expect(center.locator('article')).toHaveAttribute('data-state', 'done', { timeout: 20000 })
    await expect(center).toContainText('已改名 1 项')
    await expect(center.getByRole('progressbar')).toHaveAttribute('value', '100')
    await page.locator('.tasks').getByRole('button', { name: '文件管理' }).click()
    await button('已复制到此处，刷新目录').click()
    await expect(item('项目资料 (2)')).toBeVisible()
    await page.reload()
    await button('查看传输任务').click()
    await expect(center.locator('article')).toHaveAttribute('data-state', 'done')
    await expect.poll(() => center.evaluate(el => el.scrollWidth - el.clientWidth)).toBeLessThanOrEqual(1)
    const details = center.locator('details')
    await details.locator('summary').click()
    await expect(details.locator('li')).toHaveCount(2)
    await expect(details).toContainText('/接收目录/项目资料 (2)')
    await expect(details).toContainText('/接收目录/说明.txt')
    await expect(details.locator('strong')).toHaveText(['已完成', '已完成'])
    await page.screenshot({ path: info.outputPath('jobs.png'), scale: 'css' })
    await details.getByRole('button', { name: '/接收目录/项目资料 (2)' }).click()
    await expect(item('项目资料 (2)')).toBeVisible()
    await expect(button('打开 项目资料 (2)')).toBeVisible()
    const copy = join(target, '项目资料 (2)')
    expect((await readFile(join(copy, '笔记.bin'))).equals(content)).toBe(true)
    expect(await readFile(join(target, '说明.txt'), 'utf8')).toBe('multi selection')
    expect((await readFile(join(source, '笔记.bin'))).equals(content)).toBe(true)
    expect(await readdir(join(copy, '空目录'))).toEqual([])
    expect(await readFile(join(target, '项目资料', '原有.txt'), 'utf8')).toBe('不得覆盖')
    // Cutting must never remove files across hosts. Choose a remote destination without navigating away.
    await item('项目资料').first().click()
    await tool('剪切').click()
    await home.click()
    await item('archive-hub').click()
    await expect(item('项目资料')).toBeVisible()
    await expect(tool('跨主机粘贴')).toHaveCount(0)
    if (mobile) {
      await item('项目资料').click()
      await tool('复制').click()
      await button('选择目标主机').click()
    } else {
      await item('项目资料').click({ button: 'right' })
      await button('更多操作').click()
      await button('复制到其他主机').click()
    }
    const picker = dialog.getByRole('region', { name: '选择目标位置' })
    await picker.getByRole('searchbox').fill('other-host')
    await expect(picker).toContainText('没有匹配的主机')
    await picker.getByRole('searchbox').fill('backup')
    await picker.getByRole('button', { name: /backup-nas/ }).click()
    await picker.getByRole('button', { name: '接收目录' }).click()
    await expect(picker.getByRole('button', { name: '选择当前目录' })).toBeEnabled()
    await page.screenshot({ path: info.outputPath('pick.png'), scale: 'css' })
    await picker.getByRole('button', { name: '选择当前目录' }).click()
    await expect(dialog).toContainText('/接收目录')
    await button('更换目标').click()
    await picker.getByRole('button', { name: '取消' }).click()
    await expect(dialog).toContainText('/接收目录')
    await dialog.getByRole('radio', { name: /跳过同名项/ }).check()
    await button('开始复制').click()
    await expect(center).toContainText('全部跳过')
    expect(await readdir(target)).toHaveLength(3)
    // Terminate only this test's isolated Hub while its destination is
    // stopped in preflight. A restart must never release a pending write.
    const desktopURL = page.url()
    const targetID = (await api('files/transfers', {}))[0].to
    const id = randomBytes(16).toString('hex')
    await page.goto('about:blank')
    agent.kill('SIGSTOP')
    try {
      await api('files/transfer-start', { id, from: '', to: targetID, paths: ['说明.txt'], directory: '接收目录', conflict: 'rename' })
      const exit = once(hub, 'exit')
      hub.kill('SIGKILL')
      await exit
    } finally { agent.kill('SIGCONT') }
    await launchHub()
    await expect.poll(async () => (await api('nodes')).nodes.some((n: NodeInfo) => n.id === targetID && n.status === 'live'),
      { timeout: 35000, message: 'same agent reconnects after Hub restart' }).toBe(true)
    await page.goto(desktopURL)
    await button('查看传输任务').click()
    await expect(center.locator('article')).toHaveCount(3)
    await center.getByRole('button', { name: /待处理/ }).click()
    await expect(center.locator('article')).toHaveAttribute('data-state', 'paused')
    await expect(center).toContainText('待恢复')
    expect(await readdir(target)).toHaveLength(3)
    await page.screenshot({ path: info.outputPath('recovery.png'), scale: 'css' })
    await button('继续复制').click()
    await expect(center.locator('article[data-state=done]')).toHaveCount(3, { timeout: 20000 })
    expect(await readFile(join(target, '说明 (2).txt'), 'utf8')).toBe('multi selection')
    await center.locator('article').filter({ hasText: '说明 (2).txt' }).getByRole('button', { name: '移除记录' }).click()
    await button('确认移除').click()
    await expect(center.locator('article')).toHaveCount(2)
    await button('清除记录').click()
    await button('确认清除').click()
    await expect(center).toContainText('还没有跨主机复制任务')
    expect(await readdir(target)).toHaveLength(4)
    expect(await readdir(join(root, 'archive-hub', 'transfer-queue'))).toEqual([])
    expect(unexpected).toEqual([])
    if (proxy) expect([...proxy.escaped]).toEqual([])
  } finally {
    try { await Promise.all(children.map(stop)) }
    finally { await rm(root, { recursive: true, force: true }) }
  }
})
