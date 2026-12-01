# Codex review prompt — isotope recognition, MS2 mirror, native OpenMS

你要做的是**独立代码审查**，不是修改代码。工作根目录是当前仓库快照；所有读取、命令和临时文件限制在快照内，不要访问或修改快照外内容。

## Context

IsoMetAtlas 是 LC-MS 非靶向代谢组学数据引擎。上一轮审查的 10 项正确性问题已修复，证据在 `docs/claude-fix-report-20261201.md`。本轮新增了：

1. Go backend 原生 OpenMS 模式（`--openms-root`），打包版不再需要 Docker；
2. macOS OpenMS bundle 构建工具；
3. Rust 同位素识别 + C12/C13 轻重候选配对；
4. Rust MS2 碎片镜像验证；
5. 对应报告和 Quarto HTML。

审查重点是**本轮新增代码和它和已有数据契约的关系**，不是重新审阅全部旧代码。

## 审查范围

```text
engine/src/isotope.rs
engine/src/ms2_mirror.rs
engine/src/mzml.rs            (read_ms2_spectrum)
engine/src/main.rs            (isotope / ms2-mirror / ms2-spectrum subcommands)
engine/src/lib.rs
backend/internal/jobs/openms.go
backend/internal/jobs/manager.go
backend/internal/jobs/runner.go
backend/cmd/isometatlas-api/main.go
packaging/macos/build_openms_bundle.sh
packaging/macos/README.md
scripts/isotope_report_figures.py
docs/isotope-pairing-prototype-20261201.md
docs/isotope-ms2-mirror-report.qmd
docs/c18-banjixing-post-review-20261201.md
HANDOFF.md
```

可参考的数据契约：`docs/data-contracts.md`、`docs/architecture.md`、`docs/scientific-boundaries.md`。

## 非目标

- 不要求重新跑 59 样本全量数据；
- 不要求启动 Docker；
- 不要求运行 MS-DIAL / MS-FINDER；
- 不要求实现 DIA、compound identity、FDR 或谱库导出；
- 不把“尚未实现 feature viewer / dmg”当缺陷。

## Review contract invariants

请逐项验证，给出 `PASS / FAIL / NOT VERIFIED` 与 `file:line` 证据。不要只跑现有测试就宣布通过。

### 1. 同位素链识别（isotope.rs）

- 只接受 `m/z` 差为 `n × 1.00335483507 / |z|`、RT 在容差内、charge 兼容的父峰；
- 不允许循环、负 shift 或错误父峰；
- natural isotope 链和 C13 label envelope 不应被算法本身硬编码成同一种语义；
- `chain_id`、`chain_start_index`、`isotope_index`、`parent_index` 一致；
- 空 feature、无信号 feature、charge 0、负/non-finite 数值不会 panic 或产生错误计数；
- `monoisotopic-features.csv` 只写 chain start，列/样本映射正确，缺失强度写空而不是 0；
- 输出是审计层，不修改原始 consensus 表。

### 2. 轻重候选配对（isotope.rs）

- 只从有 C12 信号的 chain start 出发；
- 搜索 `m/z_light + n × 1.003355 / z`，n、charge、RT、m/z 容差正确；
- `clean` 的门槛（fraction、enrichment、opposite-group、natural isotope）一致；
- natural isotope 子峰关系、incomplete labeling、低 enrichment 必须被 flag；
- 同一 light 多候选的 rank / tie / ambiguous 语义正确；
- 候选去重键 `(heavy, n, charge)` 不会把不同候选误合并；
- 空输入、极端容差、无 C12/C13 样本时不会 panic；
- 输出 CSV 的字段与报告/后续 mirror 输入兼容。

### 3. MS2 镜像（ms2_mirror.rs）

- consensus 的 per-sample m/z/RT 与 assignment 表的 feature 匹配是否正确；
- assignment 只使用 `best_owner=true`，不会把 shared_non_owner/no_feature 当证据；
- sample → assignment 文件、sample → mzML 路径映射是否正确，缺失文件是否优雅处理；
- m/zML scan index 与 assignment 的 `ms2_scan_index` 是否一致；
- fragment shift 的 charge 1–3、n × 1.003355 / z 是否正确；
- cosine 的归一化、sqrt 强度、峰匹配 tolerance、one-to-one 使用是否正确；
- unshifted control 与 shifted cosine 的语义是否正确；
- `supported`、`supported_ambiguous`、`weak`、`rejected`、`no_ms2` 的判定是否与报告一致；
- 同一 light 多个 supported heavy 是否正确标为 ambiguous；
- 空 pairs、缺 MS2、缺 sample、损毁 mzML 不会 panic；
- 输出 CSV 是否可审计，报告数字是否和 `ms2-mirror-summary.json` 一致。

### 4. 数据与统计口径

- `monoisotopic-features.csv` 的 93,810 / 107,123 行、isotope children 41,504 / 43,335 是否与代码一致；
- “15 ppm / 3 s 同位素邻居数 before/after”统计是否可复现（报告里给的是 33,271→1,348 neg，33,466→1,650 pos）；
- 报告中的 supported/ambiguous/rejected/no_ms2 数字是否和当前 CSV 一致；
- 不能把候选层减少说成最终分子式/搜库已经改善；检查报告是否越界。

### 5. 原生 OpenMS 与 packaging

- `--openms-root` 模式下路径包含、symlink、取消、输出目录、duplicate 检查是否正确；
- native 模式是否仍然误调用 Docker，或 Docker 模式是否被破坏；
- `build_openms_bundle.sh` 是否会在已有目录、非 arm64、缺 conda、trim 失败时正确处理；
- 默认输出路径是否可能写进仓库/Synology 同步；
- 报告中的 bundle 大小、命令、artifact 路径是否与实际一致。

### 6. 报告和脚本

- `scripts/isotope_report_figures.py` 是否能从当前 CSV 重现图片；
- 图选择、shift、匹配逻辑是否和 Rust 结果一致；
- Quarto 报告是否能重新 render，图片/峰表链接是否存在；
- 是否出现“把 supported 当 identity”的过度声明；
- 是否出现未说明的假设或无法复现的数字。

## Required checks

在快照内实际运行并记录 cwd、命令、退出码、摘要：

```bash
cd engine
cargo test --locked
cargo clippy --all-targets

cd ../backend
go test ./...
go vet ./...
go test -race ./...
```

如果 cargo/go 不在 PATH，请记录 `NOT VERIFIED` 和原因，不要联网安装。Python/Quarto 可选：

```bash
python3 -m py_compile scripts/isotope_report_figures.py
quarto render docs/isotope-ms2-mirror-report.qmd --to html
```

可以写独立 probe/临时文件到快照的临时目录，但**不要修改被审源码**，不要 commit/push。

## Output format

先给总体结论：

```text
VERDICT: PASS | PASS WITH RESIDUAL RISKS | FAIL
```

然后：

```text
[Isotope] PASS/FAIL/NOT VERIFIED
[Pairing] ...
[MS2 mirror] ...
[Native OpenMS / packaging] ...
[Report/docs] ...
```

Findings 按严重度排序，至少包含：

```text
P0/P1/P2 — 一句话结论
file:line
具体失败场景（什么输入/状态 → 什么错误结果）
为什么违反契约
建议的最小修复方向（不要声称已经修复）
```

要求：

- 只报告能用代码或命令支撑的问题；不确定写 `PLAUSIBLE` 或 `NOT VERIFIED`；
- 不要把风格偏好、命名偏好、未来功能缺失列为 P0/P1；
- 不能把“没有 MS-DIAL/MS-FINDER 对照”或“没有标准品”判成代码 FAIL；
- 最后列出实际运行命令/结果和未运行项。
