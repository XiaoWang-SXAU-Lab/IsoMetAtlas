# Claude 补修任务：第二轮修复后的独立复核

日期：2026-12-01
项目：IsoMetAtlas

请直接阅读本文件，核实并修复下面两项剩余问题，补充回归测试，再交付结果。不要只给计划。

先阅读 `docs/claude-fix-report-20261201-round2.md`、`claude-fix-prompt-20261201-round2.md` 和 `docs/data-contracts.md`。上一轮 A–I 中，大部分修复已经通过本次复核；本次集中补完 A、D，不重新铺开全部功能。

## 边界

- 保留当前未提交工作；先检查 git status/diff，不 reset/clean、不覆盖其他修改。
- 允许修改相关源码、针对性测试和必要契约/修复报告。
- 不运行 Docker，不跑 59 样本全量数据，不读取大型 work/ 产物，不生成实验图，不运行外部参考软件。
- 使用极小合成输入。测试和构建产物隔离，禁止混入源码提交；遵循现有构建目录规则。
- 不联网安装缺失工具，不 commit/push，不发布版本，不做无关重构。
- 不把单测通过表述为 identity、FDR、准确率或建库科学验证通过。

## 本次复核结果

VERDICT: FAIL — 两个独立回归用例失败。

本次已实际执行：

- 当前源码在配置已有 WinLibs 后，`cargo test --locked`：43 tests pass。
- 使用已有便携 Go：`go test ./...`、`go vet ./...`、`CGO_ENABLED=1 go test -race ./...` 均通过。
- Python 编译检查与 unittest：23 tests pass。
- `node --test web/test/refresh-gate.test.mjs`：3 tests pass。
- `cargo clippy --all-targets`：组件未安装，NOT VERIFIED，没有联网安装。
- 当前 Rust 源码的独立副本增加两项回归期待后：2 failed，退出码 101。

独立副本在 `review-probes/round3/engine-copy/`。被审源码没有为此修改。若同步环境没有这个被忽略目录，请按下述完整 fixture 重建测试，不能仅凭目录缺失跳过问题。

注意：独立用例失败证明代码在这些输入下的行为；仍需结合契约核实预期，不能机械地只让断言通过。

## 1. 同一扫描对内，charge 选择仍会掩盖有效支持

位置：`engine/src/ms2_mirror.rs`，`compare_pair` 的 charge 循环，复核时约 855–863 行。

当前逻辑：

1. 对 charge=1..3 计算 cosine/fraction。
2. 只选择 cosine 最高的 charge。
3. 对选出的一个 charge 检查 cosine 与 matched_fraction 双阈值。

因此：高 cosine 但 fraction 不达标的 charge，仍会掩盖同一扫描对中另一个双阈值都达标的 charge。

上轮补的 best_overall/best_passing 修复了跨扫描比较，但 charge 这一层仍存在同类问题。

### 已执行的反例

默认 MirrorOptions：min_cosine=0.5，min_matched_fraction=0.1，peak_tol_ppm=20。

- light 100 个峰：m/z=100+i*10，i=0..99；前 10 个 intensity=100，其余为 1。
- heavy 共 100 个峰，按 m/z 排序：
  - i=0..8：m/z=100+i*10+Δ13C，intensity=100；
  - i=0..9：m/z=100+i*10+Δ13C/2，intensity=70；
  - i=0..80：m/z=10000+i*10，intensity=1。
- Δ13C=1.00335483507。
- PairInput 的 n_13c=1，charge_used=Some(1)。双方各一个样本、一个扫描。

当前真实 Rust 输出：

```text
charge1=(0.6648832677242005, 0.09)
charge2=(0.618090280462436, 0.1)
actual_status=weak
support_pairs=0
```

charge 2 明明通过默认双阈值，但没有成为有效支持。

独立用例名：
`ms2_mirror::independent_review::review_charge_passing_hypothesis_must_not_be_hidden`

### 最小修复要求

- 在 charge 层分别维护 best-overall 与 best-passing。
- 每个 charge 独立检查双阈值；某个 charge 通过时，该扫描对必须有支持证据。
- 将选中的有效证据及其 charge、cosine、fraction、delta、scan/sample 一起向上汇总，不能混用不同假设的字段。
- 与已有跨扫描 best-passing 逻辑协调，保留全零比较为 rejected 的修复。
- 测试上述默认阈值反例；同时覆盖所有 charge 都失败、多个 charge 通过、跨扫描有效支持及全零比较。

## 2. unresolved feature 被保留，却仍无法进入轻重候选流程

位置：`engine/src/isotope.rs`，`pair_light_heavy` 的 light_candidates 计数与入口过滤，复核时约 679 行。

D 项增加了 relationship_evidence，并在 monoisotopic 输出中保留 unresolved child，这是正确进展。但是 pairing 仍通过 `!is_chain_start` 无条件跳过这些 feature。

结果：仅因与低质量峰存在未决几何关系，真实有 C12 信号的 feature 就完全无法成为 light 候选；保留 CSV 行没有恢复后续候选流程。

### 已执行的反例

两个样本：一个 SampleGroup::C12，一个 SampleGroup::C13。

三个 ConsensusFeature，index=0/1/2，RT 均 100，charge 均 1；sample_mz/sample_rt/sample_charge 填各自对应值：

| feature | m/z | C12 intensity | C13 intensity |
|---|---:|---:|---:|
| X（index 0） | 300 | 0 | 100 |
| L（index 1） | 300+Δ13C | 100 | 0 |
| H（index 2） | 300+7×Δ13C | 0 | 100 |

使用默认 IsotopeOptions 和 PairOptions。

真实 Rust 行为：

- L 被 X 连为 child，`relationship_evidence=cross_group_only`。
- L 不是已支持的天然同位素 child，且有明确 C12 信号。
- pairing 直接跳过 L：`light_candidates=0`，`output_pairs=0`。
- L 与 H 之间符合 n_13c=6 的几何/组信号关系，却连一个未决候选也不保留。

独立用例名：
`isotope::independent_review::review_unresolved_light_still_needs_candidate_pairing`

### 先澄清语义，再做最小修复

旧的“只从 chain start 出发”规则，建立在几何 chain 可直接作为天然同位素排除依据的假设上。D 项已经区分几何未决关系与有共现证据的关系，因此需要让 pairing 的可用 light 定义与新语义一致。

- 区分已支持的天然同位素 child 与仅几何关系未决的 child。
- 对未决 child，可生成 light/heavy 候选，同时携带 light 侧 unresolved 来源与审计信息。
- 不得因此自动升级 clean，不得宣称该 feature 已确认 monoisotopic。
- 不得为了生成候选而移除天然同位素 child 的正常排除规则。
- 同步 light_candidates、lights_with/without_candidates 等计数以及文档定义。
- 如果选择更严格的策略而拒绝该候选，应提供与建库目标一致的明确理由和可检查输出，不能将其隐藏成零候选，也不能继续声称 unresolved evidence 已完整保留到 pairing 流程。

测试覆盖：上述三 feature 反例；同样本天然 child 继续排除；普通 chain start 行为不变；未决 light 的 flags/状态贯穿 mirror 输入；不把未决关系升级为 clean。

## 其他 A–I 状态

本次复核没有要求推翻以下已经落实的修复：

- 零 cosine 的实际比较不再是 no_ms2。
- 正离子反例使用配置中的 polarity，mzML 根可独立配置。
- exact RT 的评分不再除零。
- 不同 heavy 与同一 heavy 多假设歧义已分开。
- 完整候选集上判断 tie，再截断输出。
- 已知 signed charge 使用 magnitude。
- Windows/Unix 路径规范化已增加测试。
- Python/Rust 的 shifted target ppm 窗口已统一。
- 旧实验图/数字已标记历史，未在本轮重新生成。

这些修复在补改中必须保持。现有 43 个 Rust 测试不能代替新增边界用例。

## 验证与交付

1. 将两个最小回归用例加入正式测试，保留明确输入和预期；先证明旧代码失败。
2. 修复后执行 Rust 全套测试；clippy 如可用则执行，缺失则标 NOT VERIFIED。
3. 若改变 CSV/schema、flags、候选计数或下游输入，增加对应兼容性测试并更新 data-contracts 与必要文档。
4. 若改动 Go/Python 消费者，执行其相应测试；不必因 Rust 逻辑补修重跑无关前端构建。
5. 不重算历史实验数字；明确其仍为历史结果。
6. 更新 `docs/claude-fix-report-20261201-round2.md`，或新增补充报告并从该文件链接。对 A、D 分别记录最终 file:line、反例结果、测试名、命令/cwd/退出码与残余风险。
7. 最终答复仅需简述两项改动、验证结果和报告路径。不 commit/push。
