<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { applianceApi, type ShareSnapshot } from '../../api/appliance/client'
import AppIcon from '../../components/AppIcon.vue'

defineEmits<{ close: [] }>()
const snap = ref<ShareSnapshot | null>(null)
const error = ref('')

async function refresh() {
  error.value = ''
  try { snap.value = await applianceApi.shares() }
  catch (reason) { error.value = reason instanceof Error ? reason.message : '无法读取共享服务' }
}
onMounted(() => { void refresh() })
</script>

<template>
  <section class="appliance" aria-label="共享与安全">
    <header><h2><AppIcon name="shares" :size="22" />共享与安全</h2><p>查看文件根目录、SMB/NFS 共享、本机账号和 HTTPS 证书。</p></header>
    <button @click="refresh">刷新</button>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <p v-if="snap">文件根目录<br /><b>{{ snap.file_root || '未配置' }}</b></p>
    <h3>文件服务</h3>
    <ul v-if="snap">
      <li v-for="item in snap.services" :key="item.name">
        <b>{{ item.name.toUpperCase() }}</b>
        <span>端口 {{ item.port }} · {{ item.listening ? '正在监听' : '未监听' }}</span>
      </li>
    </ul>
    <h3>SMB 共享</h3>
    <p v-if="snap && !snap.smb_shares.length" class="empty">没有读到 smb.conf 中的共享。</p>
    <ul v-else-if="snap">
      <li v-for="item in snap.smb_shares" :key="item.name"><b>{{ item.name }}</b><span>{{ item.path || '未写 path' }}</span></li>
    </ul>
    <h3>NFS 导出</h3>
    <p v-if="snap && !snap.nfs_exports.length" class="empty">没有读到 /etc/exports。</p>
    <ul v-else-if="snap">
      <li v-for="item in snap.nfs_exports" :key="item.path"><b>{{ item.path }}</b><span>{{ item.clients }}</span></li>
    </ul>
    <h3>本机账号</h3>
    <p v-if="snap && !snap.users.length" class="empty">当前使用共享令牌或外部登录，没有本地用户列表。</p>
    <ul v-else-if="snap">
      <li v-for="item in snap.users" :key="item.name"><b>{{ item.name }}</b><span>{{ item.role }}</span></li>
    </ul>
    <h3>HTTPS 证书</h3>
    <p v-if="snap && !snap.certificate.configured" class="empty">当前监听未配置 TLS 证书。</p>
    <p v-else-if="snap?.certificate.error" class="warning">{{ snap.certificate.error }}</p>
    <p v-else-if="snap">{{ snap.certificate.subject }} · 剩余 {{ snap.certificate.days_left }} 天</p>
  </section>
</template>

<style scoped>
.appliance { color:#cbd5e1; } header h2 { display:flex; align-items:center; gap:8px; margin:0; } header p,.empty,li span,h3 { color:#94a3b8; font-size:13px; display:block; }
h3 { margin:16px 0 8px; color:#e2e8f0; }
button { border:1px solid #475569; border-radius:7px; background:#111e30; color:#e2e8f0; font:inherit; padding:8px 11px; cursor:pointer; }
ul { list-style:none; padding:0; display:grid; gap:10px; } li { border:1px solid #334155; border-radius:10px; padding:12px; background:#0f172a; }
.error { color:#fca5a5; } .warning { color:#fcd34d; }
</style>
