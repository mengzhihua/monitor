import type { Page } from '@playwright/test'

// Keep the actual request in Chromium (including its private .test mapping).
// Delay only delivery of the server response to the application.
export async function holdReply(page: Page, path: string) {
  let release!: () => void
  const gate = new Promise<void>(resolve => { release = resolve })
  await page.exposeFunction('untilReleased', () => gate)
  await page.evaluate(target => {
    const send = window.fetch.bind(window)
    window.fetch = async (...args) => {
      const response = await send(...args)
      if (new URL(response.url).pathname === target) {
        await (window as typeof window & { untilReleased(): Promise<void> }).untilReleased()
      }
      return response
    }
  }, path)
  return release
}
