# Findings & Decisions

## Requirements
- 有更新直接同步上游；所有交付中文；保留现有分叉行为。

## Research Findings
- 初始 HEAD/origin/main=b23f1a8e4，分支 chore/sync-latest-upstream，干净。
- upstream/main=c93eb9150，v0.1.5044，新增 176 个提交、713 文件。
- 本地定制包含品牌与发行、独立配置目录、9208 默认端口、Tauri 迁移、自动路由组默认策略/会话保持和供应商失败冷却。
- 当前 prelease.yml 在推送 main 后自动调用全平台测试并构建，publish 等待 test/build/installer 全部成功。
- 上游移除 coderun 的 goja 依赖并复用 moejs，protobuf 升至 1.36.12，发布构建增加 grpcnotrace；需核对本 fork 的独立打包脚本。
- 本机默认 Go 1.27.4，go.mod 要求 1.26.8；历史完整同步使用 1.26.8，验证需明确工具链。
- 已使用 GOTOOLCHAIN=go1.26.8，所有 Go 检查由临时 HOME/ZDOTDIR/XDG 目录隔离，固定原 GOPATH/GOMODCACHE/GOCACHE。
- 33 个交集文件的定制补丁逐行比对：除了 app.js 的 queueOfDraft 注释增加 firstToken，其余分叉增删内容与旧基线相同。
- app.js 唯一冲突文件：并存首字超时与失败冷却，accessKey 高级展开保留上游泛化；queueOfDraft 同时保存 firstToken 和 restCap。
- fork 打包脚本调用上游 Makefile，自动获得 grpcnotrace，无需另改脚本。
- 日志与验证驱动统一在 /tmp/token-proxy-sync-20261128；安装器与站点测试独立输出，避免丢失失败状态。

## Technical Decisions
| Decision | Rationale |
|----------|-----------|
| 当前源码和 fetch 结果为准 | 历史仅提示分叉边界和验证方式，均已读取当前源码核实 |

## Issues Encountered
| Issue | Resolution |
|-------|------------|
| 临时 HOME 下 Volta shim 不再找到 Node；真实 Hermes/Prime 影响未安装断言 | 测试 PATH 使用实际 Node 二进制目录、CI 的 Bun 和系统工具，不放本机代理工具的安装目录。未改全局配置。 |
| 额度曲线中英文用例读取空的 previousElementSibling | 使用同一浏览器分别测试原版 d60b43507 和本地合并，两者 Chromium 均为 20/22，通过项和 quota-curve.test.cjs:392 失败点一致。保留上游实现。 |
| 新手机子菜单、更新器子进程启动时机使测试误判 | 浏览器测试点击用户可见的菜单项；更新器测试等旧应用报告就绪后再替换目录。 |

## Resources
-

## 正式版与检查更新（2026-11-28）

- 旧版启用 `update.ManualOnly` 后，版本查询在本地直接报错。正式版查询本仓库 GitHub Latest，只返回版本、说明及固定仓库的下载页。截图所示旧客户端需手动升级一次。
- Tauri v0.1.231 使用 `releases/latest/download/latest.json`。新正式版继续携带原清单并核对固定 SHA-256，清单内 15 个平台条目的签名包仍指向原标签。
- 本地使用隔离配置、编译时注入测试地址和旧版本号，将新版可执行程序的 `update check`、`POST /api/update/check` 接到临时发布源。验证有新版显示 available，服务端返回 503 后显示真实错误。
