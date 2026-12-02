# Claude 修复框架：IsoMetAtlas 第二轮独立审查

日期：2026-12-01
工作目录：当前 IsoMetAtlas 仓库。

请直接核实问题、实施最小修复并完成验证，不要只回复方案。先阅读：

- `docs/codex-review-prompt-20261201-round2.md`
- `docs/data-contracts.md`
- `docs/isotope-pairing-prototype-20261201.md`
- `docs/isotope-ms2-mirror-report.qmd`
- `HANDOFF.md`

以下条目来自独立代码审查。行号可能随修复改变，按函数定位。逐项确认；若不成立，给出测试/代码证据，不要机械照单修改。之前修复报告中的 PASS 不能代替本轮验证。

## 目标与边界

软件目标是支持同位素标记法建库；本次重点保证 isotope → pairing → MS2 mirror → report 的证据语义和可追溯性。

- 允许修改相关源码、针对性测试及必要文档。
- 保留现有未提交工作；先查看 git status/diff，禁止 reset/clean 或覆盖其他修改。
- 不运行 Docker，不跑 59 样本全量数据，不执行 MS-DIAL/MS-FINDER，不读取大型 work/ 产物。
- 只使用极小合成输入、mock 和仓库内测试临时目录。工具缺失如实记录，不自行联网安装。
- 不 commit/push，不发布新版本，不做无关重构，不顺带实现 DIA、identity、FDR 或完整谱库导出。
- 不为了让历史报告继续成立而改动统计口径或伪造结果；已有图片/数字受缺陷影响时标记待重生成。

## 第一阶段：先修正证据分类和报告数据来源

### A. 已比较但零匹配的 MS2 不能归为 no_ms2（优先）

位置：`engine/src/ms2_mirror.rs`，`compare_pair`，原约 735/756 行。

问题：best 初始为 0，只有 shifted cosine > best 才设置 best_cosine。双方扫描存在且已比较，但所有平移 cosine 均为 0 时，最终 best_cosine=None，误判为 no_ms2，也不进入 pairs_with_ms2。

修复要求：

1. 独立追踪是否完成过有效谱图比较，不用正分数代表“有 MS2”。
2. 零分结果应保留 cosine=0、扫描/样本来源及峰数，按阈值归类为 rejected，而非 no_ms2。
3. 明确区分未找到 assignment、扫描不存在、谱图不可用、读取失败与已比较零匹配；至少让 summary/诊断可审计，不把读取失败隐藏为普通化学证据缺失。
4. pairs_with_ms2、sample_pairs、support_sample_pairs 与实际比较/支持口径一致。
5. 检查“选择最高 cosine”与 matched_fraction 双阈值是否一致：高 cosine 但 fraction 不达标的比较，不应掩盖另一个双阈值都达标的比较。明确结果采用何种证据并测试，避免 supported 计数与主状态矛盾。

最小测试：双方各 3 个有效峰且三种 charge 均无匹配 → rejected、pairs_with_ms2=1、保留扫描来源；缺任一侧 → no_ms2；另加多扫描中存在有效支持的情况。

### B. 正离子反例误读负离子谱图（优先）

位置：`scripts/isotope_report_figures.py`，main 的 rejected_natural_pos 分支，原约 319–321 行。

问题：行来自 pos mirror CSV，但 spectrum 的 polarity 两次硬编码为 neg。

修复要求：统一从示例配置传递 polarity，覆盖选行、读谱、图题与输出。不能仅改图名。用 fake spectrum/mock 断言正离子示例读 pos，负离子示例读 neg。

同时修复输入根：spectrum 当前固定 ROOT/work/full-c18，没有跟随 ISOMETATLAS_MIRROR_ROOT。明确 mirror 结果根与 mzML 根，可分开配置；不得覆盖结果根后静默读取另一批 mzML。错误信息包含实际输入路径。

在没有原数据运行授权时，不实际重生成实验图；在报告明确标记该反例待用正确 polarity 重生成，不能保留旧图为“已验证”。

## 第二阶段：修正 isotope / pairing 语义

### C. 零 RT 容差再次产生 NaN

位置：`engine/src/isotope.rs`，annotate_isotopes 与 pair_light_heavy 的 score；`engine/src/main.rs` 的 run_isotope。

CLI 共享校验允许 RT=0，但新模块直接计算 rt_error/rt_tol。

要求：沿用 exact RT match 语义，零误差的 RT score term 为 0，非零误差排除；保证 score 有限、排序和 tie 正确。公共调用边界也应校验参数，避免只有 CLI 安全。负值、NaN、Infinity 一致拒绝；0 ppm 按现有有限且 >0 的契约拒绝。

测试：RT=0 的精确 isotope 关系；RT 不同不连链；两个完全相同评分的 pair 仍 ambiguous；输出不含 NaN/Infinity。

### D. 几何 ladder 不应自动等价为天然同位素

位置：`engine/src/isotope.rs`，annotate_isotopes 的 parent 搜索、pair_light_heavy 的 natural_isotope_like、write_monoisotopic。

反例：light m/z=300，仅 C12 样本有强度；heavy m/z=301.00335483507，仅 C13 样本有强度；相同 RT/charge=1。现有 parent 判据只要求任意样本信号，因此两者连链；同链又被硬编码 natural_isotope_like，无法 clean，heavy 还从 monoisotopic 输出移除。

先制定并记录明确语义，再改代码：

- 几何上符合 isotope ladder 与有共现证据支持的 natural isotope relationship 分开表示。
- 跨 C12/C13 的纯组特异信号不能仅凭同链被断言为天然同位素并直接删除。
- 可用组内共现/强度关系等最小证据区分；证据不足时保留 unresolved/候选，不包装成已验证天然或标记关系。
- 保留原始 consensus 不变，审计层包含关系来源和分类理由。
- monoisotopic 的保留/删除规则与上述证据类型一致；如调整“chain start”定义或输出 schema，更新所有消费者和契约，不能悄悄改变含义。

测试至少包括：同一样本自然 M/M+1；仅跨组出现的 C12/C13 pair；多峰 labeled envelope；无共现证据；低 enrichment/incomplete labeling。

这是实现与证据语义修复，不要求推出新的完整 isotope 统计模型，也不得宣称具有准确率/FDR 保证。

### E. 相同 heavy 的多个 charge 假设不能当多个 heavy

位置：`engine/src/isotope.rs` 的 (heavy,n,charge) 候选键；`engine/src/ms2_mirror.rs` 的 PairInput 与 supported_by_light。

反例：charge 未知，mass difference=6×Δ13C，同一 heavy 可产生 (n=6,z=1)、(12,2)、(18,3)。mirror 对这些行分别搜索 fragment charge，可重复得到支持，随后按行数标成多个 heavy 的 supported_ambiguous。

要求：保留不同假设及其审计信息，但按不同 heavy_feature_index 统计“多个 heavy”。同一 heavy 的 n/charge 未决应单独标识，不得误称已消歧或静默丢掉替代假设。检查 PairInput 是否需要携带 precursor charge_used，以及 summary/CSV/docs 如何分别表达两种歧义。

测试：一个 heavy 三个等价假设；两个不同 heavy 均 supported；一个 heavy 的多个非等价假设；过滤 clean 输入后的统计。

### F. 截断不能消除 tie

位置：`engine/src/isotope.rs`，ranked.truncate 后的 tie 检查，原约 734–736 行。

要求：完整候选集合上先确定 tie/ambiguity，再按输出上限截断；同分添加稳定的次级排序，不能由 HashMap 遍历决定输出。只保留一行时仍携带真实 ambiguity；仅输出行数上限不应改变扫描/feature 级歧义统计。

测试：两候选同分，max_candidates_per_light=1 和 10 的歧义结论一致；重复运行输出顺序一致。

### G. 带符号 charge 的 |z| 契约

位置：`engine/src/isotope.rs` 的 charge_candidates 与 charge_compatible。

当前负 charge 一律退回 1–3 搜索，但兼容检查又按带符号数比较，导致例如 -1/-1 无法连链。

要求：明确 charge 是带符号电荷还是 magnitude，符合文档的 |z| 间隔；未知 0 单独处理，已知值不随意退回猜测。用安全绝对值处理 i32::MIN，非法值清晰拒绝而非 panic。测试正/负 charge、charge=0、不兼容 charge，必要时覆盖 chain 内多个 parent 的 charge 一致性。

## 第三阶段：路径映射与图表一致性

### H. mirror 的 Windows/相对路径映射

位置：`engine/src/ms2_mirror.rs`，assignment_path、mzml_path、resolve_side/load_assignments。

问题：polarity 只通过字符串 /neg/ 与 /pos/ 判断；D:\\dataset\\mzml\\neg\\sample.mzML 和 neg/sample.mzML 可能静默映射失败。

要求：统一路径组件规范化或使用显式元数据映射。支持文档允许的 Windows、Unix、/work/ 和相对形式；跨平台解析不能依赖宿主 Path 对另一平台分隔符的解释。stem、sample、polarity 一致；未能映射/文件缺失应有诊断，不静默当无 MS2。不要在测试中访问真实外部路径；所有 fixture 在测试目录中。

测试：Windows backslash full path、Unix full path、/work/mzml/neg/...、mzml/neg/...、neg/...、缺 polarity、缺 assignment、缺 mzML。

### I. 报告匹配窗口与 Rust 一致

位置：`scripts/isotope_report_figures.py` match_peaks，`engine/src/ms2_mirror.rs` cosine。

Python 使用 light_mz×ppm；Rust 使用 (light_mz+shift)×ppm。

边界反例：light=100、shift=20、heavy=120.0022、20 ppm；Rust 窗口 0.0024 接受，Python 窗口 0.002 拒绝。

要求：采用同一 ppm 定义和 one-to-one 匹配规则，并测试上述边界。保留报告已说明的 top-70 展示与 top-100 评分差异，但明确所有实际参数；不要将展示匹配数冒充评分匹配数。读取/保存 run 参数和来源，避免图中沿用来自别的输入或配置的分数。

## 报告与数据处理

- 审核 docs/isotope-pairing-prototype-20261201.md、QMD、HANDOFF 对 no_ms2、多个 heavy、天然同位素和 clean 的叙述。
- 若语义修复使历史统计不再代表当前实现，保留历史参数/版本及原数字，明确标为历史结果、待授权重算；不要推算或伪造新数字。
- 93,810/107,123 monoisotopic 行、41,504/43,335 children、15ppm/3s before/after 邻居数，以及 mirror 各状态计数，没有读取/重跑实验产物就不能标记本轮 VERIFIED。
- 对邻居数统计若缺可复用实现，可补一个接受小表的纯函数/CLI及测试，明确 charge、pair 去重、ppm 基准、RT、分母；不运行大型数据。
- supported 是正交候选证据，不是 identity；unshifted control 如果只记录、不用于支持门槛，应明确说明，不能宣称算法已排除所有未位移相似谱。

## 验证与交付

### 必须执行（工具可用时）

- engine/: cargo test --locked；cargo clippy --all-targets。
- backend/: go test ./...；go vet ./...；go test -race ./...。
- 根目录：python -m py_compile scripts/isotope_report_figures.py；python -m unittest discover -s scripts/tests -p 'test_*.py'。
- 前端改动时运行现有针对性测试及构建；本次不要求改 UI。
- Python 图表逻辑增加不依赖真实 mzML 的 mock/合成单测。
- Quarto 仅在不会伪装旧图/旧数字为已重算且环境可用时渲染检查；否则列 NOT VERIFIED。

本轮独立审查环境：cargo test 因 dlltool.exe 不在 PATH 失败，clippy 组件缺失，go 不在 PATH；Python 19 个测试与 Vue gate 3 个测试通过。以上是环境观察，不是代码免检理由。可使用仓库文档说明的已有工具链，不联网安装；构建/临时目录按适用仓库要求隔离，不污染同步源码树。

修复前先建立针对性失败用例，修复后验证；避免写只复述实现而无法捕捉反例的测试。Rust 反例在本轮审查主要由代码路径支持，不能声称本轮独立审查已成功执行 Rust probe。

### 交付报告

写入 `docs/claude-fix-report-20261201-round2.md`，逐项 A–I 给出：

1. VERIFIED FIXED / NOT APPLICABLE / NOT VERIFIED。
2. 最终 file:line、修复前输入→错误结果、修复后结果和测试名称。
3. CSV/schema/统计口径及兼容性变化。
4. 实际命令、cwd、退出码、工具链失败和未运行项。
5. 哪些实验图/数字仍需之后授权重生成，哪些仅为历史结果。

最终答复简要列出改动、验证与残余风险。不提交 Git，不推送，不把“本轮单测通过”写成科学建库验证通过。
