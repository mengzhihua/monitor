<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { auth } from '../../api/auth'
import { pluginsApi } from '../../api/plugins/client'
import type { PlatformInfo } from '../../api/plugins/types'
import { ApiError } from '../../api/transport'
import AppIcon from '../../components/AppIcon.vue'
import { canOpenDesktop, needsDesktopHTTPConsent } from './model/pluginPolicy'

const props = defineProps<{ platform: PlatformInfo; gate?: boolean }>()
const emit = defineEmits<{ changed: [enabled: boolean, allowHTTP?: boolean]; openDesktop: [] }>()
const needsConsent = computed(() => needsDesktopHTTPConsent(props.platform))
const saving = ref(false)
const error = ref('')
let revision = 0
// Another tab can revoke access before an earlier save returns.
watch([() => props.platform.cloud_desktop, () => props.platform.cloud_desktop_allow_http], () => {
  revision++
  error.value = ''
}, { flush: 'sync' })
onBeforeUnmount(() => { revision++ })

async function toggle(event: Event, http = false) {
  const input = event.target as HTMLInputElement
  const checked = input.checked
  if (saving.value) return
  const token = auth.token
  const current = revision
  saving.value = true
  error.value = ''
  try {
    const saved = await pluginsApi.setCloudDesktop(http || checked, http ? checked : undefined)
    if (current === revision && token === auth.token) emit('changed', saved.enabled, saved.allow_http)
  } catch (reason) {
    if (current === revision && token === auth.token) {
      input.checked = (http ? props.platform.cloud_desktop_allow_http : props.platform.cloud_desktop) === true
      error.value = reason instanceof ApiError ? reason.detail : '云桌面设置保存失败，请重新读取设置。'
    }
  } finally { saving.value = false }
}

defineExpose({ canLeave: () => !saving.value })
</script>

<template>
  <section class="desktop-plugin" :class="{ gate }" :aria-label="gate ? '文件管理连接设置' : '个人插件'">
    <h3><AppIcon name="computer" :size="19" />{{ gate ? '通过 HTTP 打开云桌面' : '个人插件' }}</h3>
    <label v-if="!gate && (!needsConsent || platform.cloud_desktop)">
      <input type="checkbox" :checked="platform.cloud_desktop" :disabled="saving || needsConsent" @change="toggle($event)" />
      启用云桌面
    </label>
    <p v-if="needsConsent">当前连接使用 HTTP。{{ platform.cloud_desktop ? '勾选下方选项后可访问文件。' : '勾选下方选项将同时启用云桌面。' }}</p>
    <p v-else>在「我的电脑」中浏览和管理已注册主机的文件。设置仅对当前账号生效。</p>
    <div v-if="typeof platform.cloud_desktop_allow_http === 'boolean' && (platform.cloud_desktop || needsConsent)" class="http-access">
      <div class="risk"><AppIcon name="warning" :size="17" /><strong>HTTP 明文传输</strong></div>
      <p id="desktop-http-risk">登录凭据、文件内容和操作可能被截获或篡改。仅在可信网络中开启。此授权会同步到本服务上当前账号的所有设备，可在插件管理中关闭。</p>
      <label>
        <input type="checkbox" :checked="platform.cloud_desktop_allow_http" :disabled="saving"
          aria-describedby="desktop-http-risk" @change="toggle($event, true)" />
        <span>允许 HTTP 文件管理，我已了解并接受风险</span>
      </label>
    </div>
    <p v-if="saving" role="status">正在保存…</p>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <button v-if="!gate && canOpenDesktop(platform)" :disabled="saving" @click="emit('openDesktop')">打开云桌面</button>
  </section>
</template>

<style scoped>
.desktop-plugin { box-sizing: border-box; color: #dbe7f3; background: #0f1c2e; border: 1px solid #334155; border-radius: 10px; padding: 16px; margin: 0 0 16px; font-size: 14px; line-height: 1.65; }
.gate { max-width: 620px; margin: 4vh auto 0; }
h3, .risk, label { display: flex; align-items: center; gap: 8px; }
h3 { font-size: 16px; color: #f1f5f9; margin: 0 0 10px; }
h3 .app-icon { color: #5eead4; }
p { margin: 4px 0 0; color: #a5b6ca; font-size: 13px; }
label { width: fit-content; cursor: pointer; }
input { flex: none; margin: 0; width: 17px; height: 17px; accent-color: #5eead4; cursor: pointer; }
.http-access { margin-top: 12px; padding: 12px 14px; background: #262319; border: 1px solid #69512d; border-radius: 8px; }
.risk { color: #fdd48a; }
.http-access p { color: #dec9a8; max-width: 62em; margin: 4px 0 8px; }
.http-access label { color: #fff5e5; }
.error { color: #fca5a5; overflow-wrap: anywhere; }
button { margin-top: 14px; padding: 7px 14px; background: #13413f; border: 1px solid #2d766e; color: #bcfbef; border-radius: 7px; font: inherit; cursor: pointer; }
button:hover { background: #17514e; }
input:disabled, button:disabled { cursor: wait; opacity: .6; }
input:focus-visible, button:focus-visible { outline: 2px solid #5eead4; outline-offset: 3px; }
@media (max-width: 640px) {
  .desktop-plugin, .http-access { padding: 12px; }
  label, button { min-height: 44px; }
  .gate { margin-top: 8px; }
}
</style>
