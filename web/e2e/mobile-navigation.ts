import { expect, type Page } from '@playwright/test'

/** The phone toolbar lives in its accessible native dialog. */
export async function openTools(page: Page, category?: string) {
  const dock = page.getByRole('navigation', { name: '手机导航', exact: true })
  const sheet = page.getByRole('dialog', { name: '更多功能', exact: true })
  const phone = await page.evaluate(() => matchMedia('(max-width: 760px)').matches)
  if (phone && !await sheet.isVisible()) {
    await expect(dock).toBeVisible()
    await expect(sheet).toBeHidden()
    await dock.getByRole('button', { name: '更多', exact: true }).click()
  }
  const menu = phone ? sheet : page.getByRole('navigation', { name: '功能模块' })
  if (category) {
    const group = menu.getByRole('button', { name: category, exact: true })
    await expect(group).toBeVisible()
    if (await group.getAttribute('aria-expanded') !== 'true') await group.click()
  }
  return menu
}

export async function openTool(page: Page, category: string, title: string) {
  const menu = await openTools(page, category)
  await menu.getByTitle(title, { exact: true }).click()
}

export async function workspace(page: Page, section: 'charts' | 'operations') {
  const dock = page.getByRole('navigation', { name: '手机导航', exact: true })
  if (await page.evaluate(() => matchMedia('(max-width: 760px)').matches)) {
    await expect(dock).toBeVisible()
    await dock.getByRole('button', { name: section === 'charts' ? '图表' : '总览', exact: true }).click()
  } else {
    await page.getByRole('button', { name: section === 'charts' ? '指标图表' : '运维总览', exact: true }).click()
  }
}
