# 构建与验收脚本

下列命令均从**仓库根目录**执行。`make all` 按顺序构建 Web 和 Go 服务端；`make core` 只编译 Go，依赖已经生成的内嵌 Web 资源。

## 构建和打包

| 脚本 | 用途 | 输出 |
| --- | --- | --- |
| `build.sh` | 无 make 时构建 Web / monitord / 交叉编译（VERSION 与 `-dev+hash` 规则同 Makefile） | `core/bin/monitord` 等 |
| `build-android-server.sh` | 编译 Android Go 二进制并调用独立 Kotlin 工程的 Gradle | `android/app/src/main/jniLibs/`、`android/app/build/outputs/apk/` |
| `package-macos-app.sh` | 将已有 Universal `.app` 拆分架构并打包 | 调用者指定的目录，发布流程使用 `dist/` |
| `package-server-release.py` | 受控构建 8 个服务端目标并生成白名单归档、macOS Universal、提交清单和 SHA-256 | `dist/monitor-<版本>-<提交>/` |
| `package-server-release_test.py` | 校验错版本/旧构建、符号链接、归档白名单和原目录保护 | 终端测试结果 |
| `check-release-assets.py <目录> <v版本>` | 正式发布 16 个附件完整性、文件安全性与 SHA-256 生成；发布流水线继续逐项复核校验和 | `SHA256SUMS.txt` |
| `check-release-version.py` | 检查 VERSION、Go 默认版本、Web 包和锁文件一致 | 不一致时返回失败 |
| `sync-release-version.py <版本>` | 在发版提交前统一写入上述版本文件，Release 不自动升版本 | 修改源码版本，需验证并提交 |
| `check_release_version_test.py` | 用隔离 Git 历史验证升版本、降级、错标签及严格检查 | 终端测试结果，不改仓库标签 |
| `stamp_app_version.py` | 发布构建前同步 Flutter 应用版本 | 修改调用者指定的 `pubspec.yaml` 或构建产物 `version.json` |
| `stamp_app_version_test.py` | 验证版本写入规则 | 终端测试结果 |

前两个脚本的参数见文件头注释。Android 打包前需 `make web`，macOS 打包前需完成 Flutter Universal 构建。

服务端正式打包使用 `make package-server`：先构建内嵌 Web，再由脚本以根目录 `VERSION` 编译二进制并记录 SHA-256 构建收据，随后打包。需要已提交且干净的工作树；拒绝错平台、非当前提交、脏源码或缺失/不匹配构建收据的二进制。单独运行 `python3 scripts/package-server-release.py` 只打包已具备匹配收据的构建，`--build-only` 可只编译，`--target linux-amd64 --no-universal` 可限制目标。不会覆盖已有发布目录，可用 `--output-root` 指定新的父目录。

归档按明确的文件白名单收录说明和示例，包含模块工作台、服务端边界、[插件平台](../docs/27-plugin-platform.md)和[主机硬件](../docs/33-host-hardware.md)说明，以及 `examples/plugins/heartbeat/plugin.json` 和可执行的 `collector.sh`。心跳示例供 macOS/Linux 手动复制到配置的 `plugins.dir` 后扫描安装，解压或默认启动不会自动执行它。打包不递归复制插件目录，不包含本机 `monitor.yaml`、插件控制状态、密码、运行数据或私有文件，并拒绝输入文件及其父目录中的符号链接。

## 验收

日常开发使用下列分层入口，Node 版本遵循根目录 `.node-version`，Web 依赖由 `make web` 安装。先完成 Web 构建，再运行 Go 测试；不要在 Go 编译时并发替换内嵌资源。

| 命令 | 范围 | 前置条件 |
| --- | --- | --- |
| `make test-fast` | 版本、脚本 fixture、前端模型/架构/类型和启动/API/Registry/Trapper 等重点 Go 包 | 已生成内嵌 UI、Go/Node 与 Web 依赖 |
| `make test-web` | Node 原生模型及进程 fixture、架构检查、应用与全部 Playwright 夹具/配置的 TypeScript 检查 | Node 与 Web 依赖，无需编译服务端或启动浏览器 |
| `make test-docs` | README、脚本说明及 `docs/*.md` 中的本地行内 Markdown 链接、标题锚点及检查器 fixture | Python 3，无需网络 |
| `make check-storage` | 按[体积与存储规范](../README.md#体积与存储规范)检查 Git 索引，报告原始字节数、产物、大文件和重复副本 | Git、Python 3，先暂存要提交的文件 |
| `make test-scripts` | 文档与存储检查、打包、版本同步、App 版本写入、运行基准、soak 时间线和资源采样器 fixture | Git、Python 3，无需真实服务 |
| `make test` | 脚本、全量 Go vet/race 和前端检查 | 已生成内嵌 UI、Go/Node 与 Web 依赖 |
| `make test-platform` | 顺序重建 Web/服务端，平台相关 Go 竞态、真实插件和 SAML-only 认证、插件管理与 API 浏览器验收 | macOS/Linux、Go/Node/Python 与 Playwright Chromium |

快速检查用于开发反馈；交付仍执行 `make test` 及受影响功能的真实服务/浏览器验收。纯模型测试位于 `web/tests/`，通过 `node --test` 直接载入 TypeScript 模型，不启动浏览器；浏览器测试保留请求、订阅、绘制和交互验证。CI 的 Web 阶段也执行模型及脚本 fixture。

`make test-scripts` 包含 `make test-docs`，CI 沿用同一入口。文档检查忽略代码块与外部 URL，检查本地文件/目录及 Markdown ATX 标题、重复标题和显式锚点；不检查引用式链接、HTML href、外部站点可达性或命令行为，仍需针对变更运行实际示例。

`web/tsconfig.e2e.json` 将 Playwright 测试纳入现有 `typecheck` 和生产构建检查，测试里的接口类型错误会在启动浏览器之前失败。`make test-platform` 自动生成当前内嵌界面和原生二进制，避免用上一次构建验证新源码；插件与 SAML 进程验收各自使用临时目录和随机端口，浏览器主服务仍可通过 `MONITOR_E2E_PORT` 改端口。

首次使用浏览器测试先运行 `cd web && npx playwright install chromium`；本机已有 Google Chrome 时可改用 `MONITOR_BROWSER_CHANNEL=chrome make test-platform`，无需额外下载。CI 使用 Playwright Chromium，本机 Chrome 与 CI Chromium 的验证结果分别记录。

| 脚本 | 检查范围 | 运行方式 |
| --- | --- | --- |
| `smoke.sh` | Agent / Hub API、默认密码、claim 和 ring | `bash scripts/smoke.sh` |
| `verify-default-auth.py` | 默认认证、错误密码、WebSocket 拒绝、重启和重置 | `python3 scripts/verify-default-auth.py` |
| `verify-plugin-platform.py` | 清单包在线安装、真实采样、启停重启、版本冲突、持久化、坏包隔离与进程回收（macOS/Linux） | `python3 scripts/verify-plugin-platform.py` |
| `verify-operations.py` | 2.0 真实采样、处置/个人视图持久化、服务重启、单条/批量版本冲突及历史查询导出 | `python3 scripts/verify-operations.py` |
| `verify-windows-packaging.ps1` | Windows 原生启动/重启、空格路径、重复启动拒绝、PID 复用与程序路径校验 | `./scripts/verify-windows-packaging.ps1`（Windows PowerShell 环境） |
| `verify-service-workflow.py` | 真实告警、服务配置预览和并发保存、权限隔离、交接范围、重启及离线备份恢复 | `python3 scripts/verify-service-workflow.py` |
| `verify-notifications.py` | 本机真实内存触发通知、HTTP 成功/503、静默/路由、凭据隐藏、只读权限及重启计数边界 | `python3 scripts/verify-notifications.py` |
| `verify-alert-rules.py` | 规则预览无写入、RBAC、原子批次、并发版本、两次重启、覆盖/删除/恢复与损坏文件拒绝启动 | `python3 scripts/verify-alert-rules.py` |
| `verify-zabbix-gap.py` | `docs/15-zabbix-gap.md` 差距矩阵「证据」列中的源码路径在仓库内存在 | `python3 scripts/verify-zabbix-gap.py`（`verify_zabbix_gap_test.py` 为 fixture 测试） |
| `verify-maintenance.py` | 预约开始、精确告警范围、活动计划重启、到期恢复新提醒、重叠取消、并发与只读权限、第二次重启保留取消记录 | `python3 scripts/verify-maintenance.py` |
| `verify-apps-identity.py` | macOS 进程身份、完整快照、历史计数、认证与退出清理 | `python3 scripts/verify-apps-identity.py --require-clean-startup` |
| `verify-durability.py` | 强杀恢复、离线备份和恢复；可验证旧版本数据升级及从升级前备份回滚 | `python3 scripts/verify-durability.py`；跨版本加 `--upgrade-from <旧版程序> --bin <新版程序>` |
| `load-hub.py` | 模拟节点阶梯负载、Hub 重启历史校验 | `python3 scripts/load-hub.py` |
| `verify-agent-hub.py` | 真实 Agent/Hub 长连接、浏览器同款 WebSocket 鉴权、远程进程权限、告警转发、stale/offline、断线补传、重启历史及错误密钥拒绝 | `python3 scripts/verify-agent-hub.py`；MQTT 路径加 `--protocol mqtt` |
| `soak.py` | 指定时长的持续采集和查询测量；可 `--seed-data-dir` 复制真实数据、自动 heap、RSS/heap 报警阈值 | `python3 scripts/soak.py --seconds 120` |
| `sample-resources.py` | 只读观察已有 monitord，每次重新识别 PID，保存资源统计及采样空白 | `python3 scripts/sample-resources.py --seconds 86400 --pid-file /path/to/monitord.pid --output reports/resources.json` |
| `capture-heap.py` | 对运行中的 monitord 抓取管理员鉴权的 heap profile（可抓两次做 diff） | `python3 scripts/capture-heap.py --url http://127.0.0.1:19999 --token "$TOKEN" --output reports/heap.pb` |
| `verify-packaging-pidfile.py` | 诱饵进程不得被 start/stop 误杀；真实实例可停 | `python3 scripts/verify-packaging-pidfile.py` |
| `benchmark-runtime.py` | macOS/Linux 默认采集器下的固定12请求/秒负载、接口延迟及主进程 CPU/RSS | `python3 scripts/benchmark-runtime.py --output reports/runtime.json` |
| `benchmark-browser.mjs` | 遍历100张模拟图表后的画布、DOM、事件监听器和 GC 后 JS 堆 | `node scripts/benchmark-browser.mjs --output reports/browser.json` |
| `e2e-server.mjs` | 为 Playwright 启动临时服务 | 由 `web/playwright.config.ts` 调用，无需手动启动 |
| `e2e-process.test.mjs` | 浏览器服务夹具的真实子进程退出、启动失败与资源清理 | `node --test scripts/e2e-process.test.mjs`，无需编译或浏览器 |

运行验收前先 `make all`。`make acceptance` 串联 Go/Web、默认认证、恢复、运维记录重启持久化、macOS 进程身份、Hub 负载、持续采集、浏览器、Flutter 和跨平台编译，所需环境见 [验收记录](../docs/05-acceptance.md)。进程身份脚本只在 macOS 上运行，`--require-clean-startup` 同时要求启动和稳定阶段的采集失败数为零；其他平台由 Go 测试覆盖通用采集逻辑。

命令行进程测试使用临时配置和数据，读取测试目录生成的密码，不使用部署密码。冒烟占用 `19998` / `18999`，浏览器测试占用 `19997`；其余 Python 进程测试选择本机空闲端口。

浏览器服务夹具统一处理正常退出、二进制缺失、准备失败、SIGINT/SIGTERM 和父 runner 消失：先停止本次子进程，最多等 5 秒后升级 SIGKILL，再等最多 1 秒，随后关闭通知接收器及其活跃连接并删除临时目录。Unix 子进程使用本 fixture 独立进程组，清理不按进程名查找，也不影响其他测试或已部署服务。8 项真实子进程 fixture 已纳入 Web 的 `npm run test:unit`，由 `make test-web` 和 CI 执行；其中 POSIX 信号及父进程重归属用例在 Windows 跳过，macOS 僵尸进程组用例只在该平台运行。

清理完成同时要求子进程已回收、其进程组已消失。macOS 僵尸进程组短暂返回 EPERM 时在原期限内重试；持续权限错误仍报告失败，不能据此认定进程已退出。

Playwright 显式发送 SIGTERM 并预留 10 秒清理窗口，避免默认强杀包装进程跳过上述退出逻辑。直接 SIGKILL 包装进程本身无法执行清理。

通知验收和浏览器测试的通知接收器仅绑定 `127.0.0.1` 随机端口，分别返回 HTTP 204 / 503，不连接真实第三方通知服务。`verify-notifications.py --binary <路径>` 可直接验证包内二进制。它重启同一临时数据目录，验证通知诊断不会把上次启动的发送结果算作当前进程结果；原有告警日志仍按既有方式保存。

`verify-maintenance.py` 同样支持 `--binary`，使用两条基于真实内存的测试告警和本机 HTTP 接收器。它为其中一条安排 12 秒维护窗口，期间重启，验证另一条仍发送、问题仍显示，维护结束后按 `repeat` 周期产生新提醒；随后验证重叠计划、取消和第二次重启。配置、凭据、采样和发送记录仅存在于隔离测试目录或内存。

`verify-alert-rules.py` 支持 `--binary`，使用隔离临时目录与静默健康引擎，不配置外部通知。详细生效与回退边界见 [告警规则工作台](../docs/13-alert-rule-workbench.md)。

`verify-agent-hub.py` 需要 Node 24 的原生 WebSocket，使用随机临时凭据、独立数据目录和随机回环端口；凭据通过 stdin 传给客户端，不出现在命令行或报告中。它真实暂停/恢复自己的 Agent、停止/重启自己的 Hub，并逐值比对断线期间采集的历史。`make acceptance` 和 Linux CI 同时运行 JSON stream 与 MQTT 路径。这是本机进程间验收，不代表公网、TLS 或真实多机部署验收。

保存报告时统一放入被 Git 忽略的 `reports/`：

```sh
mkdir -p reports
python3 scripts/load-hub.py --output reports/hub-load.json
python3 scripts/soak.py --seconds 120 --output reports/agent-soak.json
```

浏览器截图和 trace 保留 Playwright 的原生位置 `web/test-results/`；Flutter、Gradle 产物保留各工程自己的 `build/`。不要把产物移进源码目录，也不要提交真实配置、密码、备份或日志。

### 已有服务的资源采样

`sample-resources.py` 是仓库提供的替代采样器，适用于 Linux/macOS 上已经运行的服务；不启动或停止被观察进程。每次采样重新读取 `--pid-file` 并校验进程身份；也可用 `--binary` 限定可执行文件。不指定筛选条件时仅匹配名为 `monitord` 的进程，多实例时报告歧义而不盲选。进程消失、PID 切换、探测超时都作为独立状态记录，不把缺失数据写成零资源占用；CPU 增量不会跨进程重启拼接。

```sh
python3 scripts/sample-resources.py --seconds 86400 --interval 10 \
  --summary-every 1800 --pid-file /path/to/data/monitord.pid \
  --output reports/resources-20261025.json
```

默认每 30 分钟原子更新 JSON 汇总，开始、到期及 SIGINT/SIGTERM 也写汇总；逐次观测写入同名 `.samples.jsonl`，因此中断后仍有中间证据。输出必须使用新路径，防止覆盖旧证据。汇总统计 RSS 和主进程 CPU（一个核心为 100%），记录 wall/monotonic/可用的连续开机时钟及异常跨度；这些时间差是暂停、调度阻塞或时钟调整的线索，不能单凭它们判断平台暂停原因。SIGKILL 或断电无法保证最后一次汇总写入。

`soak.py` 使用自己启动的隔离实例，其 PID 生命周期与上述观察器不同。它每 30 分钟按时间写中间报告（`--report-every`），保存实际时间线和超阈值采样空白；默认空白阈值为 `max(120, 3 * sample_every)` 秒，可用 `--max-sample-gap` 调整。发现断档或明显时钟跳变会使验收失败，不能将机器暂停期间当作连续采集通过。脚本不修改宿主机电源或云平台暂停策略。

CI 的 `browser (desktop)` 和 `browser (mobile)` 分别运行，彼此失败不会取消另一项目；默认和 CI 均为零重试。`retain-on-failure` 从首次执行就记录 trace，失败后保留 `test-results/<用例目录>/trace.zip` 和失败截图，不需要先重试才有证据。CI 另外生成 `playwright-report/index.html` 与 `test-results/results.json`，后者记录项目、用例、错误和尝试序号。

浏览器步骤失败后仍上传 `browser-acceptance-<desktop|mobile>-<run_id>-<run_attempt>`，保留 14 天；手动重跑会使用新的 artifact 名称，便于对照首次失败与后续结果。下载并解压对应手机 artifact 后，从 `web/` 运行 `npx playwright show-report <解压目录>/playwright-report`，或 `npx playwright show-trace <解压目录>/test-results/<用例目录>/trace.zip`。若浏览器安装或服务启动阶段失败，可能没有用例 trace，应同时保留该次 Actions 日志。真实插件进程用例 `plugin-runtime.spec.ts` 因使用临时生成凭据而明确关闭 trace，仍保留断言结果；不要为诊断而强制覆盖该设置。

本地复现应另设 `--output` 目录，避免下一次运行清空首次失败 trace；需要同样的 HTML/JSON 报告时设置 `CI=1`，并用 `PLAYWRIGHT_HTML_OUTPUT_DIR`、`PLAYWRIGHT_JSON_OUTPUT_FILE` 分别指向该次独立证据目录，避免报告被后续运行覆盖。偶发失败即使重跑通过，也应保留原始报告并继续定位，不能据此认定功能缺陷已修复。

两个 `benchmark-*` 脚本都支持 `--binary` 和 `--label`，可对不同版本构建重复同一场景。运行对比时避免同时编译或运行其它压测；运行基准默认先预热15秒再采样60秒，CPU百分比以单个逻辑核为100%，只计 `monitord` 主进程，不含外部采集命令或浏览器。浏览器基准需要先在 `web/` 安装依赖，默认使用 Chrome；`--channel chromium` 使用已安装的 Playwright Chromium。模拟历史数据只有3行，测量的是保留资源，不代表生产查询吞吐或系统总内存。两者均使用自建临时服务并在结束后删除临时凭据和数据，JSON旁保留测试服务日志。

运行基准可加 `--include-children --child-sample-interval 0.2`，补充外部采集命令的开销：`process_tree_lifetime` 使用 `wait4` 统计本次启动的服务及已回收后代的 CPU，包含启动、预热、测量和退出全程，不能当作60秒稳定区间的 CPU。`child_process_sampling` 按进程表快照统计服务及直接子进程的 RSS，可能重复计算共享页；短命令和瞬时峰值可能漏采，因此子进程 CPU、启动数量和最大 RSS 只是观测下限，平均值/p95 是采样统计。对比两版时保持相同采样间隔；采样工具本身的开销不计入服务 CPU。
