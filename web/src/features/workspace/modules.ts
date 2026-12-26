import { defineAsyncComponent, type Component, type AsyncComponentLoader } from 'vue'
import ModuleLoading from './ModuleLoading.vue'
import type { PlatformInfo } from '../../api/plugins/types'
import { canOpenDesktop, pluginAccess } from '../plugins/model/pluginPolicy'
import type { WorkspaceScope } from './model/workspaceScope'

export type WorkspaceId = 'setup' | 'operations' | 'charts' | 'services' | 'alarms' | 'rules' | 'functions' | 'logs' | 'files' | 'shell' | 'ai' | 'weights' | 'contexts' | 'nodes' | 'hub' | 'cloud' | 'templates' | 'config' | 'plugins' | 'backups' | 'scheduler' | 'containers' | 'storage' | 'shares' | 'downloads' | 'network' | 'advisor' | 'photos' | 'media' | 'usb' | 'info' | 'ups' | 'snapshots' | 'resources' | 'accounts' | 'ddns' | 'proxy' | 'iscsi' | 'firewall' | 'snmp' | 'rsync' | 'vpn' | 'dhcp' | 'dns' | 'bonjour' | 'ldap' | 'quota' | 'afp' | 'printers' | 'dlna' | 'autoblock' | 'mail' | 'ntp' | 'syslog' | 'ftp' | 'radius' | 'tftp' | 'webdav' | 'ssh' | 'telnet' | 'antivirus' | 'certificates' | 'lockout' | 'smb' | 'nfs' | 'timemachine' | 'wsd' | 'mariadb' | 'webstation' | `appui-${string}`
export interface ModuleContext { hub: boolean; admin: boolean; personal: boolean; authenticated: boolean; functions: number; logs: boolean; platform?: PlatformInfo }
export interface WorkspaceModule {
  id: WorkspaceId; label: string; title: string; description: string
  group: '监控' | '诊断分析' | '管理'; scope: WorkspaceScope; component: Component
  available?: (context: ModuleContext) => boolean
}

function lazyModule(loader: AsyncComponentLoader) {
  return defineAsyncComponent({ loader, loadingComponent: ModuleLoading, delay: 150, timeout: 30_000 })
}

// One registration controls the desktop rail, phone launcher, URL and lazy view.
// API permissions remain authoritative; availability only controls navigation.
export const modules: WorkspaceModule[] = [
  { id: 'operations', scope: 'global', label: '运维总览', title: '运维总览', description: '问题、主机资源与处理进度', group: '监控', component: lazyModule(() => import('../../components/OperationsPanel.vue')) },
  { id: 'charts', scope: 'node', label: '指标图表', title: '指标图表', description: '按资源分类浏览实时与历史指标', group: '监控', component: lazyModule(() => import('../metrics/MetricsWorkspace.vue')) },
  { id: 'services', scope: 'local', label: '服务与拓扑', title: '服务与拓扑', description: '本机服务状态与告警历史', group: '监控', component: lazyModule(() => import('../../components/ServicesPanel.vue')) },
  { id: 'alarms', scope: 'node', label: '告警', title: '告警中心', description: '当前告警与状态变化', group: '监控', component: lazyModule(() => import('../../components/AlarmsPanel.vue')) },
  { id: 'ai', scope: 'node', label: 'AI 分析', title: 'AI 分析', description: '分析监控快照与生成修复方案', group: '诊断分析', component: lazyModule(() => import('../../components/AIAnalysisPanel.vue')) },
  { id: 'functions', scope: 'node', label: '进程与诊断', title: 'Functions（实时进程表等）', description: '实时进程与诊断', group: '诊断分析', available: c => c.functions > 0, component: lazyModule(() => import('../../components/FunctionsPanel.vue')) },
  { id: 'logs', scope: 'node', label: '日志', title: '日志', description: '查询当前节点日志', group: '诊断分析', available: c => c.logs, component: lazyModule(() => import('../../components/LogsPanel.vue')) },
  { id: 'files', scope: 'global', label: '云桌面', title: '主机文件管理', description: '从我的电脑浏览主机文件', group: '管理', available: c => c.admin && c.personal && c.authenticated && canOpenDesktop(c.platform), component: lazyModule(() => import('../files/FileManager.vue')) },
  { id: 'shell', scope: 'node', label: 'WebShell', title: 'WebShell 主机终端', description: '本机 Shell 与 SSH 交互终端', group: '诊断分析', available: c => c.admin && c.personal && c.authenticated, component: lazyModule(() => import('../../components/ShellPanel.vue')) },
  { id: 'weights', scope: 'node', label: '异常顾问', title: '异常顾问 / 关联分析', description: '异常与指标关联', group: '诊断分析', component: lazyModule(() => import('../../components/WeightsPanel.vue')) },
  { id: 'contexts', scope: 'node', label: '指标目录', title: 'Context 总览', description: '按指标类型浏览', group: '诊断分析', component: lazyModule(() => import('../../components/ContextsPanel.vue')) },
  { id: 'setup', scope: 'local', label: '接入检查', title: '接入与运行检查', description: '采集、保存、告警与通知验证', group: '管理', component: lazyModule(() => import('../../components/SetupPanel.vue')) },
  { id: 'rules', scope: 'local', label: '告警规则', title: '本机告警规则', description: '查看与管理本机规则', group: '管理', component: lazyModule(() => import('../../components/AlertRulesPanel.vue')) },
  { id: 'nodes', scope: 'global', label: '节点管理', title: '节点管理', description: '节点连接、切换与离线清理', group: '管理', available: c => c.hub, component: lazyModule(() => import('./NodeInventory.vue')) },
  { id: 'hub', scope: 'global', label: 'Hub', title: 'Hub：Space / Room / claim', description: '节点分组与接入', group: '管理', available: c => c.hub, component: lazyModule(() => import('../../components/HubPanel.vue')) },
  { id: 'cloud', scope: 'global', label: 'Cloud', title: 'Cloud 控制台', description: '云节点控制台', group: '管理', available: c => c.hub, component: lazyModule(() => import('../../components/CloudPanel.vue')) },
  { id: 'templates', scope: 'global', label: '模板', title: 'Zabbix 模板 / 主机组 / 资产', description: '主机组与资产模板', group: '管理', available: c => c.hub, component: lazyModule(() => import('../../components/TemplatesPanel.vue')) },
  { id: 'plugins', scope: 'local', label: '插件管理', title: '本机插件管理', description: '插件目录、运行状态与启停', group: '管理', available: c => (c.admin && c.personal && c.authenticated && typeof c.platform?.cloud_desktop === 'boolean') || pluginAccess(c.platform, c.admin ? 'admin' : 'viewer', c.authenticated).read, component: lazyModule(() => import('../plugins/PluginsWorkspace.vue')) },
  { id: 'backups', scope: 'local', label: '文件备份', title: '文件备份与恢复', description: '备份文件根目录中的文件夹', group: '管理', available: c => c.admin && c.personal && c.authenticated && canOpenDesktop(c.platform), component: lazyModule(() => import('../appliance/BackupWorkspace.vue')) },
  { id: 'scheduler', scope: 'local', label: '任务计划', title: '本机任务计划', description: '按间隔运行插件函数或白名单命令', group: '管理', available: c => c.admin && c.personal && c.authenticated, component: lazyModule(() => import('../appliance/SchedulerWorkspace.vue')) },
  { id: 'containers', scope: 'local', label: '容器', title: '本机容器', description: '查看并启停 Docker 或 Podman 容器', group: '管理', available: c => c.admin && c.personal && c.authenticated, component: lazyModule(() => import('../appliance/ContainersWorkspace.vue')) },
  { id: 'storage', scope: 'local', label: '存储管理', title: '本机存储管理', description: '磁盘、存储卷、RAID 与 SMART', group: '管理', available: c => c.admin && c.personal && c.authenticated, component: lazyModule(() => import('../appliance/StorageWorkspace.vue')) },
  { id: 'shares', scope: 'local', label: '共享与安全', title: '共享文件夹与安全', description: 'SMB/NFS、本机账号与证书', group: '管理', available: c => c.admin && c.personal && c.authenticated, component: lazyModule(() => import('../appliance/SharesWorkspace.vue')) },
  { id: 'downloads', scope: 'local', label: '下载中心', title: '本机下载中心', description: '把 HTTP 或 HTTPS 文件下载到文件根目录', group: '管理', available: c => c.admin && c.personal && c.authenticated, component: lazyModule(() => import('../appliance/DownloadWorkspace.vue')) },
  { id: 'network', scope: 'local', label: '网络', title: '本机网络', description: '网卡、网关与 DNS', group: '管理', available: c => c.admin && c.personal && c.authenticated, component: lazyModule(() => import('../appliance/NetworkWorkspace.vue')) },
  { id: 'advisor', scope: 'local', label: '安全顾问', title: '本机安全顾问', description: '监听端口、SSH 与防火墙', group: '管理', available: c => c.admin && c.personal && c.authenticated, component: lazyModule(() => import('../appliance/AdvisorWorkspace.vue')) },
  { id: 'photos', scope: 'local', label: '照片', title: '本机照片', description: '浏览文件根目录中的图片', group: '管理', available: c => c.admin && c.personal && c.authenticated, component: lazyModule(() => import('../appliance/PhotosWorkspace.vue')) },
  { id: 'media', scope: 'local', label: '影音', title: '本机影音', description: '播放文件根目录中的音频和视频', group: '管理', available: c => c.admin && c.personal && c.authenticated, component: lazyModule(() => import('../appliance/MediaWorkspace.vue')) },
  { id: 'usb', scope: 'local', label: 'USB 设备', title: '本机 USB 设备', description: '可移动磁盘与挂载点', group: '管理', available: c => c.admin && c.personal && c.authenticated, component: lazyModule(() => import('../appliance/UsbWorkspace.vue')) },
  { id: 'info', scope: 'local', label: '信息中心', title: '本机信息中心', description: '主机名、系统、运行时间与 NTP', group: '管理', available: c => c.admin && c.personal && c.authenticated, component: lazyModule(() => import('../appliance/InfoWorkspace.vue')) },
  { id: 'ups', scope: 'local', label: 'UPS', title: '本机 UPS', description: '电池、电源与 UPS 服务状态', group: '管理', available: c => c.admin && c.personal && c.authenticated, component: lazyModule(() => import('../appliance/UpsWorkspace.vue')) },
  { id: 'snapshots', scope: 'local', label: '快照', title: '本机快照', description: 'btrfs 与 ZFS 快照清单', group: '管理', available: c => c.admin && c.personal && c.authenticated, component: lazyModule(() => import('../appliance/SnapshotWorkspace.vue')) },
  { id: 'resources', scope: 'local', label: '资源监视器', title: '本机资源监视器', description: 'CPU、内存、磁盘、网络与进程', group: '管理', available: c => c.admin && c.personal && c.authenticated, component: lazyModule(() => import('../appliance/ResourceWorkspace.vue')) },
  { id: 'accounts', scope: 'local', label: '用户与群组', title: '本机用户与群组', description: '本地用户和群组成员', group: '管理', available: c => c.admin && c.personal && c.authenticated, component: lazyModule(() => import('../appliance/AccountsWorkspace.vue')) },
  { id: 'ddns', scope: 'local', label: 'DDNS', title: '本机 DDNS', description: 'ddclient 与 inadyn 配置', group: '管理', available: c => c.admin && c.personal && c.authenticated, component: lazyModule(() => import('../appliance/DdnsWorkspace.vue')) },
  { id: 'proxy', scope: 'local', label: '反向代理', title: '本机反向代理', description: 'nginx 与 Caddy 站点', group: '管理', available: c => c.admin && c.personal && c.authenticated, component: lazyModule(() => import('../appliance/ProxyWorkspace.vue')) },
  { id: 'iscsi', scope: 'local', label: 'iSCSI', title: '本机 iSCSI', description: 'LIO 目标与 LUN', group: '管理', available: c => c.admin && c.personal && c.authenticated, component: lazyModule(() => import('../appliance/IscsiWorkspace.vue')) },
  { id: 'firewall', scope: 'local', label: '防火墙', title: '本机防火墙', description: 'ufw、firewalld 与 iptables 规则', group: '管理', available: c => c.admin && c.personal && c.authenticated, component: lazyModule(() => import('../appliance/FirewallWorkspace.vue')) },
  { id: 'snmp', scope: 'local', label: 'SNMP', title: '本机 SNMP', description: '监听状态、位置与联系人', group: '管理', available: c => c.admin && c.personal && c.authenticated, component: lazyModule(() => import('../appliance/SnmpWorkspace.vue')) },
  { id: 'rsync', scope: 'local', label: 'rsync', title: '本机 rsync', description: 'rsync 守护进程模块', group: '管理', available: c => c.admin && c.personal && c.authenticated, component: lazyModule(() => import('../appliance/RsyncWorkspace.vue')) },
  { id: 'vpn', scope: 'local', label: 'VPN', title: '本机 VPN', description: 'WireGuard 与 OpenVPN 配置', group: '管理', available: c => c.admin && c.personal && c.authenticated, component: lazyModule(() => import('../appliance/VpnWorkspace.vue')) },
  { id: 'dhcp', scope: 'local', label: 'DHCP', title: '本机 DHCP', description: '地址池与租约', group: '管理', available: c => c.admin && c.personal && c.authenticated, component: lazyModule(() => import('../appliance/DhcpWorkspace.vue')) },
  { id: 'dns', scope: 'local', label: 'DNS 服务', title: '本机 DNS 服务', description: '监听状态与 BIND 区域', group: '管理', available: c => c.admin && c.personal && c.authenticated, component: lazyModule(() => import('../appliance/DnsWorkspace.vue')) },
  { id: 'bonjour', scope: 'local', label: 'Bonjour', title: '本机 Bonjour', description: 'Avahi 服务文件', group: '管理', available: c => c.admin && c.personal && c.authenticated, component: lazyModule(() => import('../appliance/BonjourWorkspace.vue')) },
  { id: 'ldap', scope: 'local', label: 'LDAP', title: '本机 LDAP', description: '监听状态与目录后缀', group: '管理', available: c => c.admin && c.personal && c.authenticated, component: lazyModule(() => import('../appliance/LdapWorkspace.vue')) },
  { id: 'quota', scope: 'local', label: '配额', title: '本机配额', description: '用户磁盘配额', group: '管理', available: c => c.admin && c.personal && c.authenticated, component: lazyModule(() => import('../appliance/QuotaWorkspace.vue')) },
  { id: 'afp', scope: 'local', label: 'AFP', title: '本机 AFP', description: 'AFP 监听与共享', group: '管理', available: c => c.admin && c.personal && c.authenticated, component: lazyModule(() => import('../appliance/AfpWorkspace.vue')) },
  { id: 'printers', scope: 'local', label: '打印机', title: '本机打印机', description: 'CUPS 监听与打印机', group: '管理', available: c => c.admin && c.personal && c.authenticated, component: lazyModule(() => import('../appliance/PrinterWorkspace.vue')) },
  { id: 'dlna', scope: 'local', label: '媒体服务器', title: '本机媒体服务器', description: 'DLNA 监听与媒体目录', group: '管理', available: c => c.admin && c.personal && c.authenticated, component: lazyModule(() => import('../appliance/DlnaWorkspace.vue')) },
  { id: 'autoblock', scope: 'local', label: '自动封锁', title: '本机自动封锁', description: 'fail2ban 监狱清单', group: '管理', available: c => c.admin && c.personal && c.authenticated, component: lazyModule(() => import('../appliance/AutoBlockWorkspace.vue')) },
  { id: 'mail', scope: 'local', label: '邮件', title: '本机邮件服务', description: 'SMTP/IMAP 监听与域名', group: '管理', available: c => c.admin && c.personal && c.authenticated, component: lazyModule(() => import('../appliance/MailWorkspace.vue')) },
  { id: 'ntp', scope: 'local', label: 'NTP 服务', title: '本机 NTP 服务', description: '监听状态与上游服务器', group: '管理', available: c => c.admin && c.personal && c.authenticated, component: lazyModule(() => import('../appliance/NtpWorkspace.vue')) },
  { id: 'syslog', scope: 'local', label: 'Syslog', title: '本机 Syslog', description: '监听状态与转发目标', group: '管理', available: c => c.admin && c.personal && c.authenticated, component: lazyModule(() => import('../appliance/SyslogWorkspace.vue')) },
  { id: 'ftp', scope: 'local', label: 'FTP', title: '本机 FTP', description: '监听状态与访问设置', group: '管理', available: c => c.admin && c.personal && c.authenticated, component: lazyModule(() => import('../appliance/FtpWorkspace.vue')) },
  { id: 'radius', scope: 'local', label: 'RADIUS', title: '本机 RADIUS', description: '监听状态与客户端', group: '管理', available: c => c.admin && c.personal && c.authenticated, component: lazyModule(() => import('../appliance/RadiusWorkspace.vue')) },
  { id: 'tftp', scope: 'local', label: 'TFTP', title: '本机 TFTP', description: '监听状态与根目录', group: '管理', available: c => c.admin && c.personal && c.authenticated, component: lazyModule(() => import('../appliance/TftpWorkspace.vue')) },
  { id: 'webdav', scope: 'local', label: 'WebDAV', title: '本机 WebDAV', description: '监听状态与共享目录', group: '管理', available: c => c.admin && c.personal && c.authenticated, component: lazyModule(() => import('../appliance/WebdavWorkspace.vue')) },
  { id: 'ssh', scope: 'local', label: 'SSH', title: '本机 SSH', description: 'SSH 与 SFTP 设置', group: '管理', available: c => c.admin && c.personal && c.authenticated, component: lazyModule(() => import('../appliance/SshWorkspace.vue')) },
  { id: 'telnet', scope: 'local', label: 'Telnet', title: '本机 Telnet', description: '监听状态', group: '管理', available: c => c.admin && c.personal && c.authenticated, component: lazyModule(() => import('../appliance/TelnetWorkspace.vue')) },
  { id: 'antivirus', scope: 'local', label: '杀毒', title: '本机杀毒', description: 'ClamAV 状态与病毒库', group: '管理', available: c => c.admin && c.personal && c.authenticated, component: lazyModule(() => import('../appliance/AntivirusWorkspace.vue')) },
  { id: 'certificates', scope: 'local', label: '证书', title: '本机证书', description: 'TLS 证书与到期时间', group: '管理', available: c => c.admin && c.personal && c.authenticated, component: lazyModule(() => import('../appliance/CertificateWorkspace.vue')) },
  { id: 'lockout', scope: 'local', label: '账号保护', title: '本机账号保护', description: '登录失败锁定策略', group: '管理', available: c => c.admin && c.personal && c.authenticated, component: lazyModule(() => import('../appliance/LockoutWorkspace.vue')) },
  { id: 'smb', scope: 'local', label: 'SMB', title: '本机 SMB', description: 'SMB 监听、协议与共享', group: '管理', available: c => c.admin && c.personal && c.authenticated, component: lazyModule(() => import('../appliance/SmbWorkspace.vue')) },
  { id: 'nfs', scope: 'local', label: 'NFS', title: '本机 NFS', description: 'NFS 监听、版本与导出', group: '管理', available: c => c.admin && c.personal && c.authenticated, component: lazyModule(() => import('../appliance/NfsWorkspace.vue')) },
  { id: 'timemachine', scope: 'local', label: '时间机器', title: '本机时间机器', description: 'AFP 与 SMB Time Machine 目标', group: '管理', available: c => c.admin && c.personal && c.authenticated, component: lazyModule(() => import('../appliance/TimeMachineWorkspace.vue')) },
  { id: 'wsd', scope: 'local', label: 'WS-Discovery', title: '本机 WS-Discovery', description: '监听状态、主机名与工作组', group: '管理', available: c => c.admin && c.personal && c.authenticated, component: lazyModule(() => import('../appliance/WsdWorkspace.vue')) },
  { id: 'mariadb', scope: 'local', label: 'MariaDB', title: '本机 MariaDB', description: '监听状态与数据目录', group: '管理', available: c => c.admin && c.personal && c.authenticated, component: lazyModule(() => import('../appliance/MariadbWorkspace.vue')) },
  { id: 'webstation', scope: 'local', label: '网站服务', title: '本机网站服务', description: '站点根目录与 PHP 套接字', group: '管理', available: c => c.admin && c.personal && c.authenticated, component: lazyModule(() => import('../appliance/WebStationWorkspace.vue')) },
  { id: 'config', scope: 'local', label: '配置', title: '配置：本机与节点', description: '采集器、设备与节点配置', group: '管理', available: c => c.admin, component: lazyModule(() => import('../../components/ConfigPanel.vue')) },
]

export function resolveWorkspace(value: string | null): WorkspaceId {
  if (value?.startsWith('appui-') && /^appui-[a-z][a-z0-9_-]{0,63}$/.test(value)) return value as WorkspaceId
  return modules.find(module => module.id === value)?.id ?? 'operations'
}

export function pluginUIModule(id: string, label: string): WorkspaceModule {
  return {
    id: `appui-${id}`, scope: 'local', label, title: label, description: '已安装插件的工作区界面', group: '管理',
    available: c => c.admin && c.personal && c.authenticated,
    component: lazyModule(() => import('../plugins/PluginFrame.vue')),
  }
}
