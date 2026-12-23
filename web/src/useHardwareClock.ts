import { ref, watch } from 'vue'
import { pageVisible } from './visibility'

// One expiry clock per view, including host lists with hundreds of rows.
export function useHardwareClock() {
  const now = ref(Math.floor(Date.now() / 1000))
  watch(pageVisible, (visible, _, cleanup) => {
    if (!visible) return
    const tick = () => { now.value = Math.floor(Date.now() / 1000) }
    tick()
    const id = window.setInterval(tick, 1000)
    cleanup(() => window.clearInterval(id))
  }, { immediate: true })
  return now
}
