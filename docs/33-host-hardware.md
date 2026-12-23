# 主机硬件与资源查看

在**运维总览 → 主机资源**里输入主机名、处理器型号或内存关键字。例如输入 `DDR4 2667`，即可筛选同时匹配这两项的主机。搜索会先检查当前账号可见的主机，再分页。点击「硬件详情」查看机型、内存插槽和传感器来源。

在**指标图表 → 全部指标**清空筛选，选择「全部分类」或「主机资源」。页面顶部显示当前节点的硬件概览。展开「硬件详情」可以跳转到动态主频、核心频率、分项功率和 CPU 温度趋势。也可以在图表搜索框输入「主频」「分核」「功耗」或「温度」。展开「分核频率明细」可以直接对照同一行采样里每个通道的 MHz 值，缺失项保留空缺。冻结看板时会隐藏实时硬件概览，便于对照同一时间段的历史曲线。选择「整个看板返回实时」后可重新查看硬件概览。

- **Flutter 客户端**在图表列表顶部显示「主机硬件」。展开详情可以对照内存配置与额定速率、查看功率分项和传感器来源，再点指标名称查看历史。切换主机时可用处理器或内存关键字组合搜索。在 `Functions` 的 `processes` 表中可查看进程的内存占比，按线程数、CPU、内存或 PID 排序，也可暂停刷新。旧版 Agent 没有硬件清单时，客户端会保留原来的图表列表。
- **进程与诊断**中选择 `processes`。可按 CPU、常驻内存或线程数查看排名，暂停刷新可以固定当前进程表，恢复后按所选列重新读取。CPU 按单核计，多线程进程可能超过 100%。内存百分比为该进程的 RSS 除以系统报告的物理内存，多个进程可能共享页面。筛选只检查已返回的行。默认最多返回 200 行，可由 `collectors.modules.apps.top` 调整。
- **云桌面 → 我的电脑**支持组合搜索，例如 `linux DDR5 4800`。可切换图标或列表视图，按在线、离线或过期筛选，已有文件操作仍受原有权限控制。「主机信息」显示最近一次读取的配置与传感器信息，可点「刷新主机」重读。云桌面仍是[个人可选插件](27-plugin-platform.md)。

## 部署与刷新

更新 Hub 和需要显示硬件的 Agent。旧 Agent 能继续发送原来的图表，但无法提供新字段。仅更新 Hub 时不会用 Hub 的硬件代替 Agent 的硬件。主机型号、处理器规格、物理内存和插槽在进程启动时读取。硬件变更后重启对应 Agent 即可刷新。采集器不会自行安装驱动、请求提权或修改系统权限。

动态主频、功率和温度由 `cpu` 采集器驱动。采用采集白名单时，按需在原列表中保留 `cpu`、`mem` 和 `apps`，分别提供处理器与硬件传感器、内存使用率、进程表。以下最小配置适合独立验收。

```yaml
collectors:
  enabled: [cpu, mem, load, apps]
```

| 项目 | 含义 |
| --- | --- |
| 处理器 | 机型、CPU 型号、物理核心数和逻辑线程数。基础和最高频率为规格值，动态主频来自当次采样。 |
| 内存容量 | 操作系统可见的物理内存，以 GiB 或 MiB 表示。固件保留空间等因素可能导致与插槽总容量不同。 |
| 内存速率 | [SMBIOS Type 17](https://www.dmtf.org/sites/default/files/standards/documents/DSP0134_3.7.1.pdf#page=101) 中的 Configured Memory Speed 和 Speed 分别作为配置速率和额定速率，以 MT/s 表示。两项可以不同。工具仅给出 MHz 时保留原单位。 |
| 分项功率 | 整机、CPU 封装、CPU、内存、电池充放电按传感器能力展示，各范围可能重叠。电池充放电受外接电源和充电状态影响，不能作为整机用电量。 |
| CPU 温度 | 以 °C 表示，有多个可读 CPU 温度传感器时显示最高值。 |

## 不同系统能读到什么

| 系统 | 处理器、内存与功率来源 |
| --- | --- |
| Linux 和可访问相应文件的 Android 设备 | 优先读取 [CPUFreq](https://docs.kernel.org/admin-guide/pm/cpufreq.html) 的 `cpuinfo_cur_freq`，其次读取 `scaling_cur_freq`，后者可能是驱动请求值。缺少这些接口时尝试 `/proc/cpuinfo` 的 cpu MHz。内存优先读取 DMI 表，无法读取时尝试 EDAC。EDAC 通常只给出类型和容量。 |
| Linux 功率与温度 | 使用 [powercap](https://docs.kernel.org/power/powercap/powercap.html) 的能量增量和实际间隔计算瓦数，首次读取只建立基准。兼容部分带明确名称的 [hwmon](https://docs.kernel.org/hwmon/sysfs-interface.html) 功率与温度接口及 CPU 热区。[电池](https://docs.kernel.org/power/power_supply_class.html)优先取 `power_now`，仅提供电压和电流时标记为 V × I。 |
| Windows | 读取系统处理器名称、固件 SMBIOS、[处理器电源信息](https://learn.microsoft.com/en-us/windows/win32/power/processor-power-information-str)的 CurrentMhz 与可用的[电池充放电功率](https://learn.microsoft.com/en-us/windows/win32/api/winnt/ns-winnt-system_battery_state)。系统上报频率的精度依平台而异。 |
| Intel Mac | 通过 sysctl 和 AppleSMBIOS 获取规格。未读到内存插槽时尝试 `system_profiler`。仅在系统已有可用且签名匹配的 Intel Power Gadget 时读取主频、CPU 封装功率、内存功率和温度。支持的笔记本可另从 AppleSmartBattery 读取系统负载功率。 |
| Apple 芯片 Mac | 读取机型、处理器、系统内存信息和可用的电源遥测。仅当进程已具备相应权限时尝试 `powermetrics`，采样至少相隔 5 秒。报告 CPU 活跃频率或集群频率，集群读数不等同于每个核心的频率。 |
| FreeBSD | 读取系统型号、CPU 拓扑、内存总量及可用的 `dev.cpu.N.freq`。 |

如果某项显示「未上报」，先查看该主机的采集器状态，再检查固件、虚拟化层和服务账号能否提供相应接口。没有接口时保留缺项，不用额定值、热设计功耗或零值补齐。Linux 上另有可选的 `smbios_memory` 采集器，可在原本就能使用 `dmidecode` 的环境中定期记录各插槽容量、额定速率和配置速率。

macOS 上的 `load` 采集器每隔至少 5 秒在后台读取一次进程状态，只请求状态列。系统负载图表和 CPU 采集无需等待该命令完成。上一轮还未结束时不会重复发起，超时的结果会丢弃并计入采集失败。进程总数、运行数和阻塞数均来自同一次快照。该来源无法提供上下文切换计数，因此不再生成恒为零的 `system.ctxt` 图表。进程与诊断中的进程表仍由 `apps` 提供。

macOS 的硬件传感器在后台读取。每轮 CPU 采集只为新读数预留 10 毫秒的等待时间。读取稍慢时，下一轮使用原采样时间写入结果。同一采集器始终只保留一个在途请求。结果超过采集器设定的超时时间或 5 秒时丢弃，以较短者为准。硬件曲线因此可能留有空缺，CPU 使用率和内存采集可继续进行。

如果 Intel Mac 上只有整机功率在更新，先检查 Intel Power Gadget 的驱动是否可读。驱动读数中断时，前 30 秒的重试间隔从 1 秒逐步增加到 5 秒。故障持续时最长等待 1 分钟。重试在采集周期内进行，恢复后用首个有效样本重新建立基准，再计算主频和封装功率。整机功率独立采集。

## 接口与历史数据

- `GET /api/v1/info` 的 `host.hardware` 和 `readings` 来自当前服务本机。Hub 上查询远端主机应使用 `GET /api/v1/nodes` 或 `GET /api/v1/operations` 中对应主机的 `hardware` 和 `readings`。硬件信息不包含内存序列号、资产标签或原始固件表。
- `readings` 含时间戳、数据来源和最近一次的值。离线、主机数据过期或样本超过 15 秒与三个采样周期中的较大值时，接口标记 `stale` 并省略样本值。过期不会删除已保存的历史。
- 按原有节点权限访问 `/api/v1/charts` 与 `/api/v1/data`。可用图表为 `hardware.cpu_frequency`、`hardware.core_frequency`、`hardware.power`、`hardware.cpu_temperature`。仅在采到有效值后创建。分核详情保留在图表接口，主机列表只携带概要。
