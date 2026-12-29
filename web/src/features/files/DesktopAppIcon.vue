<script setup lang="ts">
import AppIcon from '../../components/AppIcon.vue'
import type { DesktopEntry } from '../workspace/contracts'
import { appIcon } from './desktopApps'
defineProps<{ app: DesktopEntry }>()
</script>

<template>
  <span class="app-tile" :data-group="app.group" :data-id="app.id">
    <AppIcon :name="app.icon || appIcon(app.id)" :size="30" />
  </span>
</template>

<style scoped>
.app-tile {
  display:grid; place-items:center; flex:none; width:var(--tile-size,48px); aspect-ratio:1;
  background:linear-gradient(150deg,var(--light,#7289f9),var(--dark,#4146ab));
  border-radius:27%; color:white; box-shadow:inset 0 1px 1px #fff7,0 4px 10px #06152a33;
}
[data-group="存储与备份"] { --light:#58c8ef; --dark:#126ca6; }
[data-group="文件服务"] { --light:#43d5b7; --dark:#077b78; }
[data-group="网络与连接"] { --light:#67bcff; --dark:#3554bf; }
[data-group="账户与安全"] { --light:#69cf90; --dark:#108465; }
[data-group="系统与设备"] { --light:#879dbc; --dark:#324664; }
[data-group="诊断分析"] { --light:#39cfdf; --dark:#077894; }
[data-id="containers"] { --light:#52bcff; --dark:#1160cf; }
[data-id="backups"] { --light:#7ab6ff; --dark:#4545c5; }
[data-id="downloads"] { --light:#7cdb9b; --dark:#098775; }
[data-id="photos"] { --light:#ffa972; --dark:#e24262; }
[data-id="media"] { --light:#bc98fb; --dark:#7f44c8; }
</style>
