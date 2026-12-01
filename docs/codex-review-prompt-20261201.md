# Codex review prompt — IsoMetAtlas M2/M3/M4

你要做的是**独立代码审查**，不是修改代码。工作根目录是本次审查仓库快照；所有读取、命令和临时文件都必须限制在快照内，不要访问或修改快照外的内容。

## Context

IsoMetAtlas 是 LC-MS 非靶向代谢组学数据引擎：

- OpenMS 负责 mzML → featureXML / consensus；
- Rust 引擎负责 per-sample、scan-level 的 MS1–MS2 association；
- Go API 负责 job orchestration、日志和 artifacts；
- Vue 是任务面板；
- Python 脚本只用于内部批处理和对比分析。

当前审查范围是本轮新增/修改的：

```text
engine/
backend/
web/
scripts/compare_assignment_runs.py
scripts/compare_ms2_reference.py
docs/data-contracts.md
docs/m2-batch-20261201.md
docs/m2-comparison-protocol.md
docs/m3-api-20261201.md
```

### 明确的非目标

以下内容是**有意的范围限制**，不要把它们本身当成缺陷，除非它们破坏了已实现的契约：

- 不做实际的 CD/tidymass 对比。用户已明确决定本轮不做；只审查 `compare_ms2_reference.py` 作为工具的正确性。没有参考数据不是代码缺陷。
- 不实现 compound identity、FDR、annotation accuracy。
- 不实现 DIA 分析分支。
- Go API 目前使用 JSON job store；SQLite/PostgreSQL、上传/注册、认证、retry、feature/MS2 浏览接口都属于后续里程碑。
- Vue 当前只是 job dashboard；feature table / MS1-MS2 viewer / ECharts 视图尚未实现。
- OpenMS/Rust 是外部进程，不要求 FFI 或库内链接。
- 不要求重新跑 59 个样本的全量数据，也不要求启动 Docker。

## Review contract invariants

请逐项验证，并给出 `PASS / FAIL / NOT VERIFIED` 与 `file:line` 证据。不要只跑现有测试就宣布通过。

### 1. Rust association semantics

检查 `engine/src/associate.rs`、`mzml.rs`、`features.rs`：

- 每个 MS2 扫描最终必须以 `best_owner` 或显式的 `no_feature` / `no_precursor` 被记录；不允许静默丢弃扫描。
- 一个 MS2 最多一个 `best_owner`；`ambiguous` 平局时不能自动选 owner；`shared_non_owner` 不能是 owner。
- `candidate_count`、`candidate_rank`、`only_best` 与 summary 计数一致。
- charge mismatch、未知 charge、`ignore_charge` 的行为符合记录。
- `mzdata` 的 RT 单位转换（分钟 → 秒）与 mzML `precursor.selectedIon` / isolation target fallback 正确。
- featureXML 解析只接受正确的 feature 层级，不把子元素误当 feature。
- 任何数值边界（0 ppm、0 RT tolerance、空 feature 表、空 MS2 表）不会 panic 或产生错误计数。

### 2. Rust batch and Parquet

检查 `engine/src/batch.rs`、`export.rs`、`main.rs`：

- dataset manifest 的 sample 过滤、polarity、`features_template` 展开正确。
- 模板占位符和 `normalized_id` 不能逃出 `features_root`；Windows 路径分隔符也要考虑。
- 单样本失败不会终止整个 batch；失败样本进入 summary，成功样本不受影响。
- 输出目录必须新或为空；不允许静默覆盖历史 run。
- `totals`、`by_polarity`、`by_role`、`by_group` 与 per-sample 结果可加总一致。
- CSV 与 Parquet 的行数、列名、nullable 语义一致；空表/单行也能写出并可读回。
- Parquet schema 的 nullable 标记与实际 `Option` 字段一致。
- `associate-batch` 的 CLI 参数和 summary 文件路径没有 off-by-one 或默认值错误。

### 3. Go API and job orchestration

检查 `backend/cmd/isometatlas-api/main.go`、`internal/jobs/*.go`、`internal/api/server.go`：

- 请求参数缺失/类型错误/未知 kind 返回 4xx，不 panic。
- OpenMS 的 `work_root` / `output_rel` / `mzml_rel` 路径包含检查正确；不能让 `..` 或绝对路径逃出工作根。
- 命令通过 `exec.Command` 的参数数组执行，不经过 shell 拼接。
- Docker 容器名、取消逻辑、`docker rm -f` 清理不会误删其他容器。
- Rust batch 和 OpenMS 的 job 状态转换正确：queued → running → succeeded/failed/cancelled。
- JSON store 的并发保存是原子的；多个 job 同时更新不会丢记录或产生无效 JSON。
- API 返回的是快照还是共享指针？是否存在 data race 或运行中 job 被外部修改？
- 日志和 artifacts 只暴露当前 job 的路径；路径列表不会泄露任意文件。
- 静态文件 SPA fallback 不会把 `/api/...` 或路径穿越请求当静态文件。
- `GET /api/jobs/{id}/log` 在日志尚未生成时返回合理状态，不是 500。

### 4. Vue dashboard

检查 `web/src/App.vue`、`api.js`、`vite.config.js`：

- 表单 payload 与 Go API 的 job schema 一致；数值/布尔字段类型正确。
- 轮询不会让旧请求覆盖新状态；创建、取消、刷新之间没有明显 race。
- 日志和 artifacts 失败时页面仍可用；不存在未处理的 Promise rejection。
- 不使用 `v-html` 或其他把外部文本当 HTML 的写法。
- 生产构建 `npm run build` 能通过；Vite proxy 配置正确。
- 不要把“尚未实现 feature viewer”当成缺陷。

### 5. Python comparison harness

检查 `scripts/compare_assignment_runs.py`、`scripts/compare_ms2_reference.py`：

- `ms2_id` / scan key / sample prefix 的规范化一致；缺失列和空值不会静默产生错误匹配。
- 一个 MS2 多行 candidate 的处理正确：`best_owner` 优先，`ambiguous` 不被当成 assigned，`shared_non_owner` 不被当成独立证据。
- 分母、`assigned_rate`、Jaccard、geometry 一致率的定义与代码一致；`neither` 的语义没有把 reference 的缺失当成负例而不说明。
- `ref_multi_feature_ms2` 统计的是不同 feature 数量，而不是重复行数。
- 几何比较只在双方都有 m/z/RT 时生效；没有几何信息时不要算进一致率分母。
- `--details` 输出、空输入、只有 `no_feature` 的输入不会崩溃。
- 不要求真实 CD/tidymass 数据；如果你愿意，可以用极小的合成 CSV 验证逻辑，但不要伪造 PASS。

## Required checks

请在快照中实际运行并记录命令、退出码和摘要；如果环境缺少工具，标记 `NOT VERIFIED` 并说明原因，不要把环境失败算成代码 FAIL。

```bash
cd engine
cargo test

cd ../backend
go test ./...
go vet ./...

cd ..
python -m py_compile scripts/compare_assignment_runs.py scripts/compare_ms2_reference.py

cd web
npm run build
```

补充要求：

- 不要启动 Docker、不要跑 59 样本全量数据、不要读取 `work/` 下的大型产物。
- Rust 如果因 MinGW/GNU linker 环境不可用而失败，记录环境信息，不要把它当作 association 逻辑失败。
- 如果 `npm run build` 因依赖未安装失败，记录 `NOT VERIFIED`，不要自行联网安装。
- 可以新增独立 probe 文件或测试到快照的临时目录（例如 `review-probes/`），但**不要修改被审源码**。所有 probe 必须在报告中列出。

## Output format

先给总体结论：

```text
VERDICT: PASS | PASS WITH RESIDUAL RISKS | FAIL
```

然后按 scope 给逐项结果：

```text
[Rust association] PASS/FAIL/NOT VERIFIED
[Rust batch/Parquet] ...
[Go API] ...
[Vue] ...
[Python comparison] ...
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

- 只报告你能用代码或实际命令支撑的问题；不确定的写 `PLAUSIBLE` 或 `NOT VERIFIED`。
- 不要把风格偏好、命名偏好、未来功能缺失列为 P0/P1。
- 不要因为“没有 CD 参考数据”而给 FAIL。
- 不要修改任何被审源码、不要 commit、不要 push、不要执行 git 写操作。
- 最后列出实际运行过的命令/结果，以及未运行项。
