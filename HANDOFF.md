# 开发交接 · 2026-12-02

## 2026-12-06 办公室 Windows 接续 + 2026-12-10 Mac 收尾（最新，先读这一节）

- 起点：分支 `feature-network-handoff-20261202`，工作树干净；本机 Windows 11 +
  Go 1.27.4 + Rust 1.99.1 + Node 24.15.0 + Python 3.13.14。GitHub fetch 因本机
  代理 `127.0.0.1` 不可达未成功；本地分支仍按上次 fetch 与 origin 同步。
- 新增 `scripts/filter_consensus.py` 和 `scripts/tests/test_filter_consensus.py`
  （8 个新测试）：consensus 表的 blank/QC/intensity/blank-ratio 过滤层。输出
  `filtered-consensus.tsv`、`filter-audit.csv`（输入/输出 feature index、C12/C13/
  labeled-group/bio/QC 分数、median intensity、blank fraction/max/ratio、逐项
  pass 标记）和 `filter-summary.json`（参数、阈值、丢弃计数、输入/输出
  SHA-256）。默认所有阈值关闭时表不变；malformed 行保留并计入 `invalid_rows`。
- 新增 `docs/feature-network-filtered-20261206.md`：11 个 preset × neg/pos 的
  feature-network 对照、clean/MS2-supported pair 保留率、legacy 13,791 Mock
  节点 overlap 与 tolerance 曲线、blank tolerance 敏感性。
- 新增 `scripts/diagnose_legacy_feature_network.py` 和对应合成测试：把 legacy
  Mock 节点/核心边匹配到 current consensus features，分类为 unmatched /
  filtered（具体过滤项）/ no edge / candidate / strong non-core / in
  component；同时输出 current 边的 correlation、shared samples、
  co-occurrence、intensity ratio 和几何误差。
- 新增 `docs/feature-network-legacy-diagnosis-20261206.md`，主要结论：
  - legacy 3,091 条 core edges 中，2,238 条（72.4%）至少一个端点未匹配，
    746 条（24.1%）端点被过滤，只有 **107 条可比**；其中 50 strong core
    （48 adduct + 2 isotope）、27 candidate、2 strong non-core、28 无 current
    edge。
  - legacy 5,155 个 clustered nodes：2,339 unmatched、1,628 filtered（labeled
    group 1,224；blank 356；both 48）、1,188 retained、136 进入 current
    component。2,105 个 legacy clusters 中只有 89 个（4.2%）有节点进入
    current component。
  - isotope 关系几乎不可比：2,663 条中只有 6 条有 current isotope edge；
    adduct 较好：428 条中 73 条有 current adduct edge，48 条 strong core。
  - 阈值敏感性：baseline 277/571 components/dedup；RT 5 s 为 340/703；
    corr 0.85/0.70 为 375/771；两者同时放松为 473/977，仍只有 legacy 2,105
    的 22.5%。阈值不是主因。
  - 3 条 retained 边（1 isotope + 2 adduct）只因 current RT 差 3.4–3.8 s
    被挡在 candidate 之外；5 条 adduct + 2 条 isotope 的 no-edge 在几何
    容差外。2 条 strong non-core adduct 边需要 engine 输出拒绝原因。
- 主要结果（filter 部分）：
  - full 表计数与 2026-12-02 的 `neg-009`/`pos-007` 完全一致。
  - 推荐 review 输入 `labeled-no-blank`（`max(C12,C13) ≥ 0.5` 且无 blank 命中）：
    neg 29,436 / pos 32,955 features；组件 neg 277/571、pos 640/1,334
    （components/dedup features）；保留 85–86% clean pairs、76–79%
    MS2-supported pairs。
  - C12-only preset 保留 0 个 light/heavy pair（C13 heavy 不通过 C12 存在
    阈值），只能用于 legacy Mock 节点对照，不能作为 isotope pairing/network
    输入。
- 本机验证：Rust **53 tests pass** + release build（Mac 54；1 个
  `#[cfg(unix)]` symlink test 在 Windows 不编译）；Go `test`/build/`vet`/
  `-race` pass；Python **32 tests pass**；web 3 tests + Vite build pass。
- 提交状态：filter layer + filtered 文档已提交 `3fc88cd`；本轮 legacy 诊断的
  脚本、测试和文档已提交并推送（同一 handoff 分支，见 `git log`）。
- 改动文件（本轮诊断）：`BUILDING.md`、`HANDOFF.md`、`NEWS.md`、
  `docs/feature-network-20261202.md`、`docs/feature-network-filtered-20261206.md`、
  `docs/feature-network-legacy-diagnosis-20261206.md`（新）、`docs/roadmap.md`、
  `scripts/diagnose_legacy_feature_network.py`（新）、
  `scripts/tests/test_diagnose_legacy_feature_network.py`（新）。
- 产物（未纳入 Git）：`work/full-c18/filtered/<polarity>-<preset>/`、
  `work/full-c18/feature-network-filtered/<polarity>-<preset>/`、
  `work/full-c18/feature-network-filtered/analysis/`，以及诊断阈值敏感性
  `neg-labeled-no-blank-{rt5,corr085,rt5corr085}/`。
- 2026-12-10 Mac 收尾：在当前 Mac 上 `git fetch` / `git push` 成功；handoff
  分支与 origin 同步，工作树干净。`origin/main` 的 `2cce1f0`（2026-12-01）与
  handoff 分支从 `95354e3` 分叉，未合并；先比较 diff，不要直接 merge。
- 建议下一步：先给 `network-edges.csv` 增加 `core_reject_reason`；再把 MS2
  mirror 状态 join 到 107 条可比 legacy 边和 27 条 candidate 上，判断
  RT/correlation 阈值是否值得放宽；不要以复现 legacy 计数为目标。

## 2026-12-04 交接摘要（历史）

- 分支：`feature-network-handoff-20261202`；2026-12-04 改动已提交并推送到 origin（`7b54ba9`）。工作树干净。
- 本机完成：
  - Go `resolveTablePath` 修复 symlinked run root 误判 + 回归测试。
  - `imat-engine ms2-mirror --fragment-shifts`：逐碎片 ¹³C 数（1..=n_13c）、`--min-labeled-fragments` 门槛、审计列 `ms2_best_shift_mode` / `ms2_best_labeled_fragments` / `ms2_best_label_shifts`；默认行为不变。
  - 59 RAW → mzML（TRFP 2.0 / Colima+Rosetta，58 新转 + 1 复用，0 失败，约 317 s），输出在 `02_Demo_test/IsoMetAtlas-demo/`。
  - full-C18 neg/pos mirror：precursor + fragment 0.5/0.7/0.8/0.85 + 随机 heavy 诱饵；0.85 时 364/314 个 supported 变体，诱饵 0/437、0/305。
  - 技术报告：`02_Demo_test/IsoMetAtlas-demo/report/2026-12-04-openms-vs-tidymass-13c-soybean.html`（单文件交互 HTML，8 图；**不纳入 Git**，随 demo 目录拷贝/同步）。
- 本机验证：Rust **54 tests pass** + release build；Go `test` / `vet` / `-race` pass；Python **23 tests pass**；web 未跑（Node 26.14.0 已安装，但 web build 未验证）。
- 本次提交（`7b54ba9`，已 push）：
  - 修改：`HANDOFF.md`、`NEWS.md`、`backend/internal/api/tables.go`、`backend/internal/api/tables_test.go`、`docs/isotope-pairing-prototype-20261201.md`、`docs/roadmap.md`、`engine/src/main.rs`、`engine/src/ms2_mirror.rs`
  - 新增：`docs/ms2-fragment-shifts-20261204.md`
- **同步风险**：代码/文档已 push；但 `02_Demo_test/IsoMetAtlas-demo/`（59 个 mzML、20 个 mirror run、报告 HTML）不在 Git，且 Synology Drive Client 与 NAS（192.168.188.126:6690）的数据通道仍报 `Failed to establish a new channel (-2)`。回家后先 `git pull` 拿代码/文档；demo 输出和报告需 SMB/同步拷贝，或在本机重跑。
- 本机环境（不在仓库内）：Colima 0.10.3 + Docker 29.10.1 + Rosetta；本地 wrapper 镜像 `imat-trfp2:2.0.0`（Dockerfile 在 demo 目录）；Node 26.14.0；macOS 构建根 `~/Library/Caches/IsoMetAtlas-build/macos-arm64`。
- 接手顺序：先读本节，再读「2026-12-04 家中 macOS 接续」和 `docs/ms2-fragment-shifts-20261204.md`。

## 定位与版本

项目：IsoMetAtlas。目标是**助攻同位素标记法代谢物建库**，以轻/重同位素（例如 ¹²C/¹³C）证据及逐样本 MS1–MS2 关联构建可审计的谱库工作流。

源码仓库：<https://github.com/XiaoWang-SXAU-Lab/IsoMetAtlas>；默认分支 `main`；发布基线 `v0.1.0` 为源码开发预发布。当前工作树包含审查修复、原生 OpenMS、macOS 打包、同位素/MS2 原型和 feature-network 后端；已推送到 `feature-network-handoff-20261202` 分支（基于 `main` 的 `95354e3`，交接提交 `41ee717`）。**尚未合并到 `main`，也尚未发布新版本**。

## 接手顺序

1. 先检查 `git status`；保留工作树修改，不要 reset/clean。交接分支为
   `feature-network-handoff-20261202`（已推送）；合并前先复核分支 diff。
2. 阅读 README、BUILDING、docs/data-contracts.md、docs/scientific-boundaries.md。
3. 阅读 `docs/claude-fix-report-20261201.md`（逐项修复证据）和 `docs/isotope-pairing-prototype-20261201.md`。
4. 在任何新改动前先跑本文件的验证命令；不要把历史 Mac 结果当作 Windows 本机结果。
5. 继续推进碎片特异性同位素证据、证据浏览和建库导出；不要直接把候选/镜像支持当作身份结论。

## 已实现与尚未实现

| 层 | 当前状态 |
|---|---|
| OpenMS / Python | 预处理、参数试验、历史 C18 内测报告；macOS 原生 OpenMS bundle |
| Rust | 单样本与 manifest batch 的 scan-level association；CSV/Parquet；同位素链/配对和 MS2 镜像验证原型 |
| Go | 任务 API、JSON store、外部进程、取消、日志、产物；Docker 与 native OpenMS；association/isotope/mirror/feature-network job |
| Vue | 任务 dashboard + CSV/TSV evidence table browser；可提交已有 association/isotope/mirror job；feature_network 目前通过 API 创建；没有谱图/Parquet viewer |
| Feature network | 同位素/加合物/ISF/recurrent ion 关系、全对中性质量兼容的加合物组件与去冗余分组；ISF 与 recurrent 不合并；见 `docs/feature-network-20261202.md` |
| 同位素建库 | 候选配对和 MS2 镜像已有原型；整理、人工审查、建库导出待实现 |

## 审查修复状态

独立审查的 10 项问题见 `docs/claude-fix-report-20261201.md`，当前工作树报告为 FIXED，并有本地测试/CLI 复现：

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

第二轮独立审查的 A–I 修复已进入工作树：零 cosine 比较不再归为 `no_ms2`、镜像诊断分离、同位素几何链与天然同位素证据分离、零 RT 有限评分、同 heavy 多电荷假设与多 heavy 分开统计、截断前判 tie、带符号 charge 按 |z|、跨平台路径、报告 polarity/ppm 一致。修复报告见 `docs/claude-fix-report-20261201-round2.md`。

这不是发布 PASS。残余风险：Windows junction/device name/trailing-dot 语义未完整覆盖；没有真实 CD/tidymass 参考表；MS2 镜像默认仍使用 precursor `n_13c`，碎片特异性模式已实现但尚未在 full-C18 上完成新旧对照；历史实验数字/图片需要授权后用当前实现重生成；没有身份/FDR/建库验证。

## 当前验证证据

在 Windows 工作树（本机）最近一次运行：

| 命令 | 结果 |
|---|---|
| `cargo test --manifest-path engine/Cargo.toml` + release build（外部 target） | 49 tests pass |
| `backend/build.ps1`（外部 build root） | go test + build pass |
| `backend/` `go vet ./...` | pass |
| `backend/` `CGO_ENABLED=1 go test -race ./...` | pass |
| `python -m unittest discover -s scripts/tests -p 'test_*.py'` | 23 tests pass |
| `web/build.ps1`（外部 build root，含 `npm test`） | 3 tests pass + Vite 6.4.6 build |

历史 Mac 验证（不是本机发布验收）：

- 原生 osx-arm64 OpenMS 59/59 成功；Rust 全量 native 结果与 baseline 一致；
- 一个 Docker OpenMS job 和一个 native job 通过 Go API；
- pre/post review 的 59 样本 assignment CSV/Parquet byte-identical。

MS2 镜像原型（本机，基于已有 consensus/assignment/mzML；以下数字是第二轮修复前的历史结果，当前实现需重跑）：

```text
neg: 38,195 pair candidates; 1,896 with MS2; 105 supported; 265 supported_ambiguous
     clean subset: 5,114 pairs; 752 with MS2; 33 supported; 50 supported_ambiguous;
                   167 weak; 502 rejected; 4,362 no_ms2
pos: 44,890 pair candidates; 1,611 with MS2; 55 supported; 98 supported_ambiguous
     clean subset: 5,173 pairs; 653 with MS2; 26 supported; 26 supported_ambiguous;
                   117 weak; 484 rejected; 4,520 no_ms2
```

Feature network 全量原型（本机，2026-12-02，当前实现）：

```text
neg: 135,314 features; 86,905 edges; 1,169 core edges; 657 components;
     1,352 dedup features; 26,583 recurrent clusters; 91,626 recurrent features
pos: 150,458 features; 118,295 edges; 2,636 core edges; 1,259 components;
     2,621 dedup features; 27,892 recurrent clusters; 104,204 recurrent features
```

这些是全量、未过滤 consensus 的描述性计数，不是 recall/精度估计；ISF 与
recurrent 均未合并。详见 `docs/feature-network-20261202.md`。

Go API `feature_network` job 已在本机通过：negative consensus 约 2 s 完成，
artifact 与 `/tables`、`/table?path=network-components.csv` 均返回正常。

## 2026-12-04 家中 macOS 接续

- 起点：分支 `feature-network-handoff-20261202`，工作树干净且与 origin 一致；`git status` 原本因 Synology FileProvider 上的松散对象极慢，已本地 repack。
- 修复 Go `resolveTablePath`：root 未做 `EvalSymlinks`，macOS `t.TempDir()` 的 `/var`→`/private/var` 会使合法表路径被误判为逃逸；新增 symlinked-root 回归测试。
- 新增 opt-in `imat-engine ms2-mirror --fragment-shifts`：逐碎片搜索 ¹³C 数 `k=1..=n_13c`，`--min-labeled-fragments`（默认 3）门槛，新增审计列 `ms2_best_shift_mode` / `ms2_best_labeled_fragments` / `ms2_best_label_shifts`；默认仍为 precursor shift。方法、限制和待跑命令见 `docs/ms2-fragment-shifts-20261204.md`。
- 本机验证：Rust **54 tests pass** + release build；Go `test` / `vet` / `-race` pass；Python **23 tests pass**；web NOT VERIFIED（本机未安装 Node）。
- mzML：NAS 数据通道仍不可用，改用本机 Docker（Colima + Rosetta）和 ThermoRawFileParser 2.0 转换 59 个 RAW：58 succeeded + 1 skipped + 0 failed，输出在 `02_Demo_test/IsoMetAtlas-demo/`（Synology 同步范围）。6 个本地旧 mzML 与新版逐谱对比：spectrum count/index/id/MS level/peak count 完全一致，仅少量 RT 尾差。
- full-C18（18 样本）mirror 对照已完成。neg（784 个有 MS2 的 clean pairs）：precursor 92 个 supported 变体；fragment 0.5/0.7/0.8/0.85 分别为 644/577/462/364。pos（657）：precursor 61；fragment 分别为 624/569/433/314。随机 heavy 诱饵（neg 437、pos 305 个可比 pair）：precursor 0；fragment 0.5 为 7/36（pos 11.8%）；0.7 为 1/6；0.8 为 0/1；**0.85 为 0/0**。review 起点用 `--min-cosine 0.85`；详见 `docs/ms2-fragment-shifts-20261204.md`。
- 结果目录：`02_Demo_test/IsoMetAtlas-demo/{mzml,ms2-mirror,logs,dataset-manifest.json,conversion-*.json}`。
- 技术报告：`02_Demo_test/IsoMetAtlas-demo/report/2026-12-04-openms-vs-tidymass-13c-soybean.html`（单文件交互 HTML，8 图，含数据表；**不纳入 Git**）。

## 数据与环境

不分发 `work/`、59 样本数据、转换器、vendor DLL、本机 tools/、依赖缓存、EXE、`review-probes/`。仓库历史报告中的统计不是本次重新跑出的结果；配置中的绝对路径需自行调整。

不要求运行 Docker、59 样本数据集或真实外部参考对照。测试临时目录放仓库内，缺工具如实记 NOT VERIFIED，不伪造 PASS。

当前机器工具链与构建目录：

- Rust stable GNU target；WinLibs `mingw64/bin` 按 `engine/build.ps1` 加入 PATH；
- Go 1.27.4 便携路径由 `backend/build.ps1` 自动查找；
- Windows 构建根：`%LOCALAPPDATA%\IsoMetAtlas-build\windows-amd64`；
- macOS 构建根：`~/Library/Caches/IsoMetAtlas-build/macos-<arch>`（Apple Silicon 为 `macos-arm64`）；
- 所有组件脚本都把 `cargo-target/`、`bin/`、`web-src/node_modules/` 和
  `web-dist/` 放在构建根中，**不要**在 Synology 同步的源码树里执行
  `cargo build`、`go build`、`npm ci` 或 `npm run build`；详见 `BUILDING.md`；
- Node 24/npm；`web/node_modules` 必须留在当前平台的构建根，不能跨平台同步；
- Synology Drive Client 不读取 `.gitignore`，需在同步任务里额外忽略
  `node_modules`、`target`、`dist`、`bin`、`packaging/macos/build`、
  `review-probes`、`review-tmp`、`*.exe`；否则删除的构建目录会被另一台机器恢复。
  具体位置见 `BUILDING.md` 的 “Synology Drive client filter”。

## 下一步

1. 对 feature network 接入过滤后的 feature table（blank/QC/intensity/blank ratio），比较组件数与旧版 13,791-node 原型；当前全量表计数不是 recall 估计。
2. 碎片特异性 ¹³C MS2 mirror 已实现为 opt-in `--fragment-shifts`，并在 full-C18 neg/pos clean pairs 上完成新旧与诱饵对照（`docs/ms2-fragment-shifts-20261204.md`）。下一步：用 `--min-cosine 0.85` 做 held-out 调参，并构造同 m/z 不同 RT 的诱饵估计异构体假阳性。
3. 已完成 Go API table 端点和 Vue CSV/TSV 证据表浏览；前端展示需求由用户确认后再做谱图 viewer、Parquet 特征表浏览和 summary 卡片。
4. 与 MS-DIAL stable-isotope carbon-number 或真实外部参考对比。
5. 做人工审核/建库导出（保留 candidate、clean、supported、supported_ambiguous 的区分）。
6. 若发布，更新 VERSION、engine/Go/web 版本和 NEWS，再打新的 prerelease tag。

## 版本管理

- VERSION、engine/Cargo.toml（及 Cargo.lock）、web/package.json/package-lock、Go health 版本应在发布时一致更新。
- NEWS.md 的 Unreleased 记录用户可见变更；发布使用 `vMAJOR.MINOR.PATCH` tag。
- 源码发布不含安装包；打包需另做许可与构建验证。
