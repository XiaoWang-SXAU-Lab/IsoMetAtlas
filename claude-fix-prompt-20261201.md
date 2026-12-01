# Claude 修复任务：IsoMetAtlas 独立审查问题

工作目录：`D:\SynologyDrive\SynologyDrive\09-IsoMetAtlas`。

请直接实施修复并完成验证，不要只给计划。先阅读 `docs/codex-review-prompt-20261201.md`、相关数据契约和仓库内适用的 AGENTS.md，再检查以下问题。审查结论是修复线索，不是不可质疑的事实：逐项验证；如不成立，给出代码/测试证据，不要为了满足清单而改坏现有行为。

## 边界

- 本次授权修改相关 Rust、Go、Vue、Python 源码、针对性测试和必要文档。
- 所有读取、写入、临时文件均限制在本仓库内；不要访问外部数据目录。测试的 TEMP/TMP/TMPDIR 应设置到仓库内临时目录。
- 不启动或运行 Docker，不执行容器清理命令，不跑 59 样本全量数据，不读取 work/ 大型产物。
- 不联网安装依赖，不 commit/push，不做无关重构，不更改已有科学结果数字来掩盖语义变化。
- 不实现 DIA、compound identity、FDR、认证、数据库迁移或 feature viewer。没有 CD/tidymass 数据不属于缺陷。
- 保留外部进程架构及现有正常输入行为。改动应小而完整；可以使用极小合成输入和假进程测试。
- `review-probes/` 是之前独立审查的辅助材料，可阅读，但不能把它当成权威测试或真实数据。

## 必须处理的问题

### 1. Rust 路径包含与输出覆盖（优先）

位置：`engine/src/batch.rs` 的 expand_features_template、process_sample 以及输出路径构造。

现状：normalized_id、polarity 没有足够校验，模板展开后直接 join features_root；输出也直接拼接这些字段。父目录片段、Windows 分隔符或绝对模板可造成逃逸。

要求：
- 对 manifest 中进入路径的字段和模板最终路径进行校验。考虑 `/`、`\`、`..`、绝对路径、盘符路径、UNC/根相对路径。
- feature 路径必须位于 features_root；assignment、Parquet、summary 必须位于本次输出根。已有符号链接/目录联接不能绕过包含检查。
- 尽量在创建输出和启动并行任务前完成验证。拒绝会映射到同一输出文件的样本，避免两个 worker 覆盖同一路径。
- 保留正常模板、sample 过滤与 polarity 行为。错误信息明确指出问题字段/样本。
- 测试只在仓库内构建目录树；不要实际读取或写入仓库外路径。

### 2. Go OpenMS 输出路径包含（优先）

位置：`backend/internal/jobs/openms.go:147` 附近及 manager 创建输出目录的逻辑。

现状：检查了 output_rel 后，又拼接未校验的 sample.Polarity 和 sample.NormalizedID；最终 outAbs 没有包含检查。

要求：校验 manifest 路径字段，并验证最终主机输出和容器 /work 路径仍位于预期根目录。检查 mzml_rel 的 `..` 精确值以及跨平台分隔符、Windows 路径形式、已有链接绕过。避免不同样本映射到同一输出路径。不得运行 Docker；用 command builder 的针对性测试验证。

### 3. 零容差和非有限数值

位置：`engine/src/associate.rs:148`、`batch.rs` 参数校验、`main.rs` 单样本入口。

复现：rt_tol_seconds=0，两个相同 m/z、RT 的候选得到 NaN score，tie_count=0，错误产生一个 owner。

要求：
- 为零 RT 容差提供明确的 exact-match 语义，避免 0/0；若选择拒绝零值，必须统一 CLI/API/文档并说明兼容性，但优先保留现有允许零 RT 的行为。
- 明确定义 0 ppm 边界：一致拒绝或正确处理，不能 panic、NaN 或错误计数。
- 拒绝负容差、NaN、Infinity 等无效参数，单样本和 batch 行为一致。
- 两个相同候选仍须 ambiguous 且无 owner；包括 only_best 模式。

### 4. featureXML 层级

位置：`engine/src/features.rs:31`。

现状：descendants() 收集所有 feature，包括 subordinate 中的 feature。

要求：只接受正确 featureMap/featureList 下的顶层 feature；不要把 subordinate 或其他嵌套元素当独立 feature。增加包含父 feature 和子 feature 的最小回归测试，验证只返回父级。

### 5. reference harness 的 assignment 语义

位置：`scripts/compare_ms2_reference.py:156–199`。

复现：参考表里只有 no_feature（feature_id 为空）、ambiguous 或 shared_non_owner 的一行，都会得到 ref_assigned=1。

要求：
- 区分“扫描存在”和“有有效 assignment”；保留未分配扫描作为分母审计信息。
- ambiguous 不能当 assigned，shared_non_owner 不能当独立 owner 证据；best owner 应优先。
- 外部表无 quality/best 元数据时，保留文档规定的 candidate 导入能力，并明确其含义；不要任意把多 candidate 表压成一个 owner。
- 明确过滤前后 candidate 数、多 feature 数和 geometry 的统计口径；ref_multi_feature_ms2 仍按不同 feature ID 而非重复行统计。
- 显式指定但缺失的列应报清晰错误，不能静默关闭过滤。校验必需列及空 key/feature 值。
- geometry 只在有效候选/证据及双方有限 m/z/RT 可用时比较；缺失几何不能进入一致率分母。
- 用极小 CSV 覆盖 no_feature、no_precursor、ambiguous、shared_non_owner、best owner、多 feature、重复行、无几何、空输入与 --details。

### 6. reference scan key 规范化

位置：`scripts/compare_ms2_reference.py:66` 附近。

复现：指定 --ref-scan-col scan 后，只有 sample_id、scan 的输入仍因默认 ms2_id 缺失提前返回 None；sample-prefix=neg: 时 full key s|scan=1 仍原样返回，无法匹配 neg:s|scan=1。

要求：显式 scan 列可独立工作；统一 bare index、scan=N、full key 的规范化；full key 内 sample 与 sample 列/prefix 一致，冲突时清晰拒绝，不静默匹配。统一数字规范化并拒绝空/无效 key。检查两个 comparison 脚本，避免空 ms2_id 合并不同记录。

### 7. Vue 请求顺序

位置：`web/src/App.vue:74`、轮询与 select/create/cancel。

失败场景：先选 A 再选 B，A 的慢响应覆盖 B；后续日志/artifacts 却使用当前 B 的 ID，造成混合显示。定时刷新也可重叠并回退状态。

要求：捕获 job ID 和请求代次，提交状态前检查仍有效；协调轮询/手动刷新/create/cancel，丢弃过期响应。日志、artifacts、job 详情属于同一选择；切换/失败时不残留上一个 job 的数据。取消必须针对用户实际看到/选中的任务。卸载时清理定时器及失效请求。保持错误处理和页面可用性。用可控延迟的 mock 验证 A/B 乱序场景，不需要真实 API 或 Docker。

### 8. Rust assigned summary

位置：`engine/src/associate.rs:178`。

复现：两个正常容差下完全相同的候选得到 ms2_assigned=1、owners=0、ambiguous=1。

要求：ms2_assigned 与契约“恰有一个 best_owner 的 scan 数”一致，ambiguous 单独统计；更新 batch totals、各 breakdown、说明文档和针对性测试，确保 only_best 不改变扫描级计数。不要重跑全数据；旧结果若 ambiguous=0 可说明数值未受影响，但不要声称重新验证过。

### 9. 空 CSV schema

位置：`engine/src/export.rs:25`。

现状：空 rows 写出零字节 CSV，但 Parquet 有 26 列 schema。

要求：空 CSV 仍写出正确且唯一的 header；非空输出不重复 header。验证空表、单行、nullable 值的 CSV/Parquet 读回，列名/顺序/行数一致，Parquet nullable 标记与 Option 字段一致。测试临时文件放仓库内。

### 10. Go job 快照独立性

位置：`backend/internal/jobs/manager.go:82`、`store.go` 的 Get/List/Save。

现状：Create 返回执行 goroutine 使用的 job 指针；store 仅做浅拷贝，Request map、slice、pointer 成员可能共享。

要求：manager/store 边界返回和保存独立快照，输入 Request 也不能由调用方后续修改影响执行；深拷贝所有可变嵌套结构，保留数字等合法 JSON 类型语义。避免只是给浅拷贝加锁。增加修改返回对象不影响 store/worker 的回归测试，并在环境允许时跑 race 检查。先确认当前 HTTP 路径是否真的存在 race，报告应区分已证实共享数据和推测的运行时竞争。

## 验证

至少执行并分别记录 cwd、命令、退出码、摘要：

1. 在 engine/ 执行 cargo test。该目录有 `.cargo/config.toml`，配置 GNU linker；不要把仓库根目录 `cargo test --manifest-path engine/Cargo.toml` 的工具链失败误报成逻辑错误。
2. 在 backend/ 执行 go test ./...、go vet ./...；可用时执行针对并发改动的 go test -race ./...。
3. Python py_compile 两个比较脚本，并执行新增的极小合成回归测试。
4. 在 web/ 执行 npm run build，以及用于乱序响应验证的针对性检查。
5. 检查 source diff，确保没有 work/ 数据变更、真实数据输出、无关依赖升级或生成物混入。

工具缺失或依赖缺失时标记 NOT VERIFIED 并写明原因，不联网安装，不把环境错误当代码失败。之前审查中 engine/ 的 7 个测试和 Vue build 成功；Go 不在 PATH；根目录 Rust 构建缺 dlltool.exe。以本次环境实际结果为准。

## 交付

- 完成源码和必要测试修复。
- 在 `docs/claude-fix-report-20261201.md` 写报告：上述 10 项逐项给 FIXED / NOT APPLICABLE / NOT VERIFIED，附 file:line 和证据。
- 列出语义/兼容性变化、真实执行命令及退出码、未验证项和残余风险。
- 不要宣称跑过 Docker、全量数据或真实 CD/tidymass 比较。
- 最终答复简要列出改动、验证结果和报告路径，不 commit/push。
