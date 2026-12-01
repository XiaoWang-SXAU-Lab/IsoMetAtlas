# 开发交接 · 2026-12-01

## 定位与版本

项目：IsoMetAtlas。目标是**助攻同位素标记法代谢物建库**，以轻/重同位素（例如 ¹²C/¹³C）证据及逐样本 MS1–MS2 关联构建可审计的谱库工作流。

源码仓库：<https://github.com/XiaoWang-SXAU-Lab/IsoMetAtlas>；默认分支 `main`；初始版本 `v0.1.0` 为源码开发预发布。组件当前版本均为 0.1.0。不要将该版本解读为已完成配对/建库或独立审查通过。

## 接手顺序

1. 先检查本机 `git status`，保留自己的修改，不用 reset/clean 覆盖工作。
2. 阅读 README、BUILDING、docs/data-contracts.md 与 docs/scientific-boundaries.md。
3. 阅读 `docs/codex-review-prompt-20261201.md` 与根目录 `claude-fix-prompt-20261201.md`。
4. 在 `codex/` 前缀的修复分支逐项验证并修复审查问题，增加有意义的小型回归测试。
5. 在 `docs/claude-fix-report-20261201.md` 写逐项结果与证据。初始交接时没有该完成报告。
6. 修复及复审后再推进同位素配对、证据浏览和建库导出；不要直接拿当前边界行为当科学结论。

## 已实现与尚未实现

| 层 | 当前状态 |
|---|---|
| OpenMS / Python | 预处理、参数试验、历史 C18 内测报告 |
| Rust | 单样本与 manifest batch 的 scan-level association；CSV/Parquet |
| Go | 任务 API、JSON store、外部进程、取消、日志和产物路径 |
| Vue | 任务 dashboard；没有 feature/MS2 viewer |
| 同位素建库 | 轻/重配对、同位素证据整合、整理与导出待实现 |

## 待修问题

独立审查结论为 FAIL；修复 prompt 含复现线索与验收要求：

1. Rust 模板/manifest 路径逃逸及输出冲突。
2. Go OpenMS 最终输出路径包含检查。
3. 零 RT 容差产生 NaN，并给平局候选错误 owner。
4. featureXML 把 subordinate feature 当独立 feature。
5. reference harness 将 no_feature、ambiguous、shared_non_owner 算 assigned。
6. reference scan-col/full-key/sample-prefix 规范化不一致。
7. Vue 旧响应覆盖新选择，混合不同 job 的详情与日志。
8. Rust ambiguous 扫描错误进入 assigned 总数。
9. 空 assignment CSV 没有 header/schema。
10. Go manager/store 的 job 返回值与嵌套数据共享可变状态。

这些是审查发现，接手者仍须逐项验证；没有修复证据不得标记 FIXED。

## 已有验证证据（历史审查，不是新发布验收）

- 在 engine/ 执行 cargo test：7 个测试通过。
- Python 两个 comparison 脚本 py_compile 通过。
- Vue npm run build 通过。
- 该审查会话 Go 不在 PATH，go test/go vet 未验证。仓库 build helper 描述了便携 Go 的发现方式。
- 根目录 Cargo --manifest-path 的附加尝试因缺 dlltool.exe 失败；不能将其当 association 逻辑失败。
- 极小独立 probes 证实 NaN 平局、nested feature、assigned 总数、空 CSV 及 reference 语义/key 问题。临时 probes 不发布，修复者应重建正式回归测试。

源 CI 的结果以 GitHub Actions 为准；不能用历史成功替代新提交检查。

## 数据与环境

不分发 work/、59 样本数据、转换器、vendor DLL、本机 tools/、依赖缓存、EXE、review-probes/。仓库历史报告中的统计不是本次重新跑出的结果；配置中的绝对路径需自行调整。

不要求运行 Docker、59 样本数据集或真实 CD/tidymass 对照。不访问大型 work/ 产物。测试临时目录放仓库内，缺工具如实记 NOT VERIFIED，不伪造 PASS。

## 版本管理

- VERSION、engine/Cargo.toml（及 Cargo.lock 对应包）、web/package.json/package-lock.json、Go health 中的应用版本应在后续发布时一致更新。
- NEWS.md 记录用户可见变更；开发先记 Unreleased。
- 发布使用 `vMAJOR.MINOR.PATCH` tag；开发快照标 prerelease，修复前不发布稳定版。
- 源码发布不含安装包；后续打包必须另做许可与构建验证。

## 本次仓库发布准备验证

发布准备时通过 backend/build.ps1 所描述的已有便携 Go 路径找到 Go 1.27.4：go test ./... 与 go vet ./... 均退出 0；此前审查“Go 不在 PATH”只描述当时的命令环境，不代表机器完全没有安装。

本次 Python comparison 脚本 py_compile 和 Vue npm run build 亦退出 0。未运行 Docker 或完整实验数据。已通过的基础测试不覆盖全部未修审查问题。

Rust 首次发布准备重编译仍因 dlltool 不在 PATH 失败；按 engine/build.ps1 的发现规则将已有 WinLibs mingw64/bin 加入当前进程 PATH 后，在 engine/ 执行 cargo test --locked 退出 0，7 个测试通过。图标接入后 Vue 再次 npm run build 退出 0。图标 PNG 的透明通道已检查，仓库与应用拷贝字节一致。

图标通过内置 ImageGen 生成，含 ¹²C/¹³C 轻重成对符号、对应谱峰与谱库意象；提示词与用途说明位于 assets/branding/。UI branding 是本次唯一应用展示改动，审查中的分析逻辑问题未在此交接任务修复。
