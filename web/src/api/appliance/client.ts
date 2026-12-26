import { download, get, send } from '../transport'

export interface BackupItem { id: string; name: string; path: string; created: number; size: number }
export interface SchedulerJob {
  id: string; name: string; interval: number; enabled: boolean
  action: { kind: 'function' | 'command'; name: string; args?: Record<string, string> }
  last_run?: number; last_error?: string
}
export interface SchedulerSnapshot { jobs: SchedulerJob[]; functions: string[]; commands: string[] }
export interface ContainerInfo { id: string; name: string; image: string; state: string; status: string }
export interface ContainerSnapshot { available: boolean; reason?: string; containers: ContainerInfo[] }
export interface StorageDisk { name: string; model?: string; size: number; rotational?: boolean; smart?: string; temperature?: number }
export interface StorageVolume { mount: string; device: string; fstype: string; total: number; free: number; used: number }
export interface StorageArray { name: string; level?: string; state?: string; devices?: string[]; detail?: string }
export interface StorageSnapshot { disks: StorageDisk[]; volumes: StorageVolume[]; arrays: StorageArray[]; smart_available: boolean; smart_reason?: string }
export interface ShareService { name: string; port: number; listening: boolean }
export interface DownloadJob { id: string; url: string; path: string; state: string; error?: string; size?: number; written: number }
export interface NetworkSnapshot { interfaces: { name: string; mac?: string; flags?: string[]; addrs: string[]; mtu?: number }[]; gateway?: string; dns: string[] }
export interface AdvisorSnapshot { listeners: { address: string; port: number }[]; checks: { name: string; status: string; detail?: string }[] }
export interface LibraryItem { path: string; name: string; kind: string; size: number; modified: number }
export interface UsbDevice { name: string; model?: string; size: number; mounts: string[] }
export interface InfoCenter {
  hostname: string; os: string; platform?: string; kernel?: string; arch: string
  uptime: number; boot_time?: number; timezone: string; now: number
  cpu_model?: string; cpu_cores: number; logical_cpus?: number; memory_total: number; version?: string
  ntp: { enabled: boolean; synchronized: boolean; timezone?: string; detail?: string }
}
export interface UpsSnapshot {
  supplies: { name: string; type?: string; status?: string; capacity?: number; model?: string }[]
  ups: { name: string; status?: string; charge?: string; runtime?: string; load?: string; source: string }[]
  reason?: string
}
export interface SnapshotInventory {
  available: boolean; reason?: string
  items: { name: string; kind: string; source?: string; created?: string }[]
}
export interface ResourceSnapshot {
  cpu_percent: number; memory_used: number; memory_total: number; memory_percent: number
  disks: { name: string; read: number; write: number }[]
  networks: { name: string; recv: number; sent: number }[]
  processes: { pid: number; name: string; cpu: number; memory: number }[]
}
export interface AccountSnapshot {
  users: { name: string; uid: string; gid: string; home?: string; shell?: string }[]
  groups: { name: string; gid: string; members: string[] }[]
  reason?: string
}
export interface DdnsSnapshot {
  clients: { name: string; path: string; provider?: string; hosts: string[] }[]
  reason?: string
}
export interface ProxySnapshot {
  sites: { name: string; listen: string[]; upstream: string[]; source: string }[]
  reason?: string
}
export interface IscsiSnapshot {
  targets: { iqn: string; luns: string[] }[]
  reason?: string
}
export interface FirewallSnapshot {
  engine?: string
  rules: { source: string; text: string }[]
  reason?: string
}
export interface SnmpSnapshot { listening: boolean; location?: string; contact?: string; reason?: string }
export interface RsyncSnapshot { modules: { name: string; path?: string }[]; reason?: string }
export interface VpnSnapshot { tunnels: { name: string; kind: string; source?: string }[]; reason?: string }
export interface DhcpSnapshot {
  ranges: { source: string; subnet?: string; start?: string; end?: string }[]
  leases: { address: string; hostname?: string; mac?: string }[]
  reason?: string
}
export interface DnsServerSnapshot { listening: boolean; engine?: string; zones: string[]; reason?: string }
export interface BonjourSnapshot { enabled: boolean; services: { name: string; file: string }[]; reason?: string }
export interface LdapSnapshot { listening_ldap: boolean; listening_ldaps: boolean; suffixes: string[]; reason?: string }
export interface QuotaSnapshot { available: boolean; entries: { user: string; used?: string; soft?: string; hard?: string; mount?: string }[]; reason?: string }
export interface AfpSnapshot { listening: boolean; shares: { name: string; path?: string }[]; reason?: string }
export interface PrinterSnapshot { listening: boolean; printers: { name: string; uri?: string; info?: string; default?: boolean }[]; reason?: string }
export interface DlnaSnapshot { listening: boolean; name?: string; port: number; media_dirs: string[]; reason?: string }
export interface AutoBlockSnapshot { available: boolean; jails: { name: string; enabled: boolean; source?: string }[]; reason?: string }
export interface MailSnapshot { hostname?: string; domain?: string; destinations: string[]; services: { name: string; port: number; listening: boolean }[]; reason?: string }
export interface NtpServerSnapshot { listening: boolean; engine?: string; servers: string[]; allow: string[]; reason?: string }
export interface SyslogSnapshot { listening_udp: boolean; listening_tcp: boolean; engine?: string; forwards: string[]; reason?: string }
export interface FtpSnapshot { listening: boolean; engine?: string; port: number; anonymous: boolean; tls: boolean; root?: string; reason?: string }
export interface RadiusSnapshot { listening_auth: boolean; listening_acct: boolean; listen_available: boolean; clients: { name: string; address?: string }[]; reason?: string }
export interface TftpSnapshot { listening: boolean; listen_available: boolean; root?: string; reason?: string }
export interface WebdavSnapshot { listening_http: boolean; listening_https: boolean; http_port: number; https_port: number; engine?: string; roots: string[]; reason?: string }
export interface SshSnapshot { listening: boolean; port: number; password_auth: boolean; pubkey_auth: boolean; permit_root_login?: string; sftp: boolean; reason?: string }
export interface TelnetSnapshot { listening: boolean; port: number; engine?: string; enabled: boolean; reason?: string }
export interface AntivirusSnapshot { listening: boolean; socket?: string; port?: number; database_dir?: string; signature_time?: number; reason?: string }
export interface CertificateSnapshot { certificates: { path: string; subject?: string; not_after?: number; days_left: number }[]; reason?: string }
export interface LockoutSnapshot { enabled: boolean; engine?: string; deny?: number; unlock_time?: number; fail_interval?: number; reason?: string }
export interface SmbSnapshot { listening: boolean; netbios: boolean; workgroup?: string; server_name?: string; min_protocol?: string; max_protocol?: string; signing?: string; shares: { name: string; path?: string; guest?: boolean }[]; reason?: string }
export interface NfsSnapshot { listening: boolean; rpcbind: boolean; versions: string[]; exports: { path: string; clients?: string }[]; reason?: string }
export interface TimeMachineSnapshot { enabled: boolean; afp_listening: boolean; smb_listening: boolean; targets: { name: string; protocol: string; path?: string }[]; reason?: string }
export interface WsdSnapshot { listening: boolean; listen_available: boolean; engine?: string; hostname?: string; workgroup?: string; reason?: string }
export interface MariadbSnapshot { listening: boolean; socket_listening: boolean; port: number; bind_address?: string; socket?: string; datadir?: string; engine?: string; reason?: string }
export interface WebStationSnapshot { listening_http: boolean; listening_https: boolean; sites: { name: string; listen: string[]; root?: string; engine: string }[]; php_sockets: string[]; reason?: string }
export interface ShareSnapshot {
  file_root: string
  services: ShareService[]
  smb_shares: { name: string; path?: string }[]
  nfs_exports: { path: string; clients?: string }[]
  users: { name: string; role: string }[]
  certificate: { configured: boolean; subject?: string; not_after?: number; days_left?: number; error?: string }
}

export const applianceApi = {
  backup: (action: string, args: Record<string, string>, signal?: AbortSignal) =>
    send<unknown>('POST', `/api/v1/files/${action}`, args, signal),
  jobs: (signal?: AbortSignal) => get<SchedulerSnapshot>('/api/v1/scheduler/jobs', signal),
  saveJob: (job: Partial<SchedulerJob>, signal?: AbortSignal) => send<SchedulerJob>('POST', '/api/v1/scheduler/jobs', job, signal),
  deleteJob: (id: string, signal?: AbortSignal) => send<{ ok: boolean }>('DELETE', `/api/v1/scheduler/jobs/${id}`, undefined, signal),
  runJob: (id: string, signal?: AbortSignal) => send<SchedulerJob>('POST', `/api/v1/scheduler/jobs/${id}/run`, {}, signal),
  containers: (signal?: AbortSignal) => get<ContainerSnapshot>('/api/v1/containers', signal),
  containerAction: (id: string, action: 'start' | 'stop' | 'restart', signal?: AbortSignal) =>
    send<{ ok: boolean }>('POST', `/api/v1/containers/${id}/${action}`, {}, signal),
  storage: (signal?: AbortSignal) => get<StorageSnapshot>('/api/v1/storage', signal),
  shares: (signal?: AbortSignal) => get<ShareSnapshot>('/api/v1/shares', signal),
  downloads: (signal?: AbortSignal) => get<{ jobs: DownloadJob[] }>('/api/v1/downloads', signal),
  startDownload: (url: string, path: string, signal?: AbortSignal) => send<DownloadJob>('POST', '/api/v1/downloads', { url, path }, signal),
  cancelDownload: (id: string, signal?: AbortSignal) => send<{ ok: boolean }>('DELETE', `/api/v1/downloads/${id}`, undefined, signal),
  network: (signal?: AbortSignal) => get<NetworkSnapshot>('/api/v1/network', signal),
  advisor: (signal?: AbortSignal) => get<AdvisorSnapshot>('/api/v1/advisor', signal),
  library: (kind: 'photo' | 'media', signal?: AbortSignal) => get<{ items: LibraryItem[] }>('/api/v1/library?kind=' + kind, signal),
  libraryContent: async (path: string, signal?: AbortSignal) => (await download('/api/v1/library/content?path=' + encodeURIComponent(path), signal)).blob(),
  libraryThumb: async (path: string, signal?: AbortSignal) => (await download('/api/v1/library/thumb?path=' + encodeURIComponent(path), signal)).blob(),
  usb: (signal?: AbortSignal) => get<{ devices: UsbDevice[] }>('/api/v1/usb', signal),
  infoCenter: (signal?: AbortSignal) => get<InfoCenter>('/api/v1/info-center', signal),
  ups: (signal?: AbortSignal) => get<UpsSnapshot>('/api/v1/ups', signal),
  snapshots: (signal?: AbortSignal) => get<SnapshotInventory>('/api/v1/snapshots', signal),
  resources: (signal?: AbortSignal) => get<ResourceSnapshot>('/api/v1/resource-monitor', signal),
  accounts: (signal?: AbortSignal) => get<AccountSnapshot>('/api/v1/accounts', signal),
  ddns: (signal?: AbortSignal) => get<DdnsSnapshot>('/api/v1/ddns', signal),
  reverseProxy: (signal?: AbortSignal) => get<ProxySnapshot>('/api/v1/reverse-proxy', signal),
  iscsi: (signal?: AbortSignal) => get<IscsiSnapshot>('/api/v1/iscsi', signal),
  firewall: (signal?: AbortSignal) => get<FirewallSnapshot>('/api/v1/firewall', signal),
  snmp: (signal?: AbortSignal) => get<SnmpSnapshot>('/api/v1/snmp', signal),
  rsync: (signal?: AbortSignal) => get<RsyncSnapshot>('/api/v1/rsync', signal),
  vpn: (signal?: AbortSignal) => get<VpnSnapshot>('/api/v1/vpn', signal),
  dhcp: (signal?: AbortSignal) => get<DhcpSnapshot>('/api/v1/dhcp', signal),
  dnsServer: (signal?: AbortSignal) => get<DnsServerSnapshot>('/api/v1/dns-server', signal),
  bonjour: (signal?: AbortSignal) => get<BonjourSnapshot>('/api/v1/bonjour', signal),
  ldap: (signal?: AbortSignal) => get<LdapSnapshot>('/api/v1/ldap', signal),
  quotas: (signal?: AbortSignal) => get<QuotaSnapshot>('/api/v1/quotas', signal),
  afp: (signal?: AbortSignal) => get<AfpSnapshot>('/api/v1/afp', signal),
  printers: (signal?: AbortSignal) => get<PrinterSnapshot>('/api/v1/printers', signal),
  dlna: (signal?: AbortSignal) => get<DlnaSnapshot>('/api/v1/dlna', signal),
  autoblock: (signal?: AbortSignal) => get<AutoBlockSnapshot>('/api/v1/autoblock', signal),
  mail: (signal?: AbortSignal) => get<MailSnapshot>('/api/v1/mail', signal),
  ntpServer: (signal?: AbortSignal) => get<NtpServerSnapshot>('/api/v1/ntp-server', signal),
  syslog: (signal?: AbortSignal) => get<SyslogSnapshot>('/api/v1/syslog', signal),
  ftp: (signal?: AbortSignal) => get<FtpSnapshot>('/api/v1/ftp', signal),
  radius: (signal?: AbortSignal) => get<RadiusSnapshot>('/api/v1/radius', signal),
  tftp: (signal?: AbortSignal) => get<TftpSnapshot>('/api/v1/tftp', signal),
  webdav: (signal?: AbortSignal) => get<WebdavSnapshot>('/api/v1/webdav', signal),
  ssh: (signal?: AbortSignal) => get<SshSnapshot>('/api/v1/ssh', signal),
  telnet: (signal?: AbortSignal) => get<TelnetSnapshot>('/api/v1/telnet', signal),
  antivirus: (signal?: AbortSignal) => get<AntivirusSnapshot>('/api/v1/antivirus', signal),
  certificates: (signal?: AbortSignal) => get<CertificateSnapshot>('/api/v1/certificates', signal),
  lockout: (signal?: AbortSignal) => get<LockoutSnapshot>('/api/v1/lockout', signal),
  smb: (signal?: AbortSignal) => get<SmbSnapshot>('/api/v1/smb', signal),
  nfs: (signal?: AbortSignal) => get<NfsSnapshot>('/api/v1/nfs', signal),
  timeMachine: (signal?: AbortSignal) => get<TimeMachineSnapshot>('/api/v1/timemachine', signal),
  wsd: (signal?: AbortSignal) => get<WsdSnapshot>('/api/v1/wsd', signal),
  mariadb: (signal?: AbortSignal) => get<MariadbSnapshot>('/api/v1/mariadb', signal),
  webStation: (signal?: AbortSignal) => get<WebStationSnapshot>('/api/v1/web-station', signal),
}
