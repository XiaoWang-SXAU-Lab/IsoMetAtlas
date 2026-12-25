# 开发交接 · 2026-12-02

## 2026-12-25 字体 A + 实时进度条 + 每步图表补齐

- 用户确认三点：选字体 A（Inter + JetBrains Mono）；运行时要有进度条动画
  并实时显示阶段文字；各步骤结果图表要与旧 workbench 对应步骤的图表丰富度
  一致。
- 字体 A：
  - `web/package.json`/`package-lock` 换为 `@fontsource-variable/inter`、
    `@fontsource-variable/jetbrains-mono`（移除 Fira 依赖）；`main.js`/
    `main.release.js` 导入变量字体；`styles/tokens.css`、`charts/theme.js`
    及各组件 scoped ECharts fontFamily 全切 Inter Variable / JetBrains Mono
    Variable；`design-system/isometatlas/MASTER.md` 同步。
  - `font-preview.html` 静态预览保留；`web/build.sh` 会重写 `web-dist`，已重新
    复制 `font-preview` 目录和页面回 `web-dist`（预览 URL 仍 200）。
- 实时进度条：
  - 后端新 `backend/internal/jobs/progress.go`：`WorkflowStepView.Progress`
    (`percent/indeterminate/stage/label/detail/completed_units/total_units/
    active_job_id/active_job_kind/elapsed_seconds/updated_at`) 在 step state
    running 时动态生成，不改产物/DB。
    * features：统计 `features/<pol>/features/<normalized>.featureXML` 已完成
      / 全部 manifest 样本（0–55%），detail `x / N samples finished ·
      running/next: ...`；consensus 阶段按 `consensus/<pol>.tsv` 写入数
      （56–92%），所有 child 完成后 finalizing 98%；
    * association：统计 `associate/assignments/**` 去重后的 assignment 输出
      文件数/样本数；
    * isotope_mirror：2×active polarities child；isotope_pairing / ms2_mirror
      阶段与 polarity（从 child out_dir）百分比推进；
    * network/annotation：按 polarity child job；QC：indeterminate。
  - 前端新 `web/src/workbench/WorkbenchProgress.vue`：步骤运行中显示在 step
    header 上方（即使切到其他步骤仍可见），有 spinner、stage pill、label、
    %/实时计时、条纹动画填充（transition 650ms；indeterminate 滑块）、
    detail（完成/总数、active job kind）；`prefers-reduced-motion` 兼容。
    `LiveWorkbench.vue` running 时轮询 500ms（原 1s）。
  - 测试 `progress_test.go`：特征文件计数/consensus/最终化、association 输出、
    isotope→mirror、QC indeterminate。真实 QA 捕获 0/29→2/29→3/29 samples，
    percent 2%→6%→7%，截图 `progress-features-1440.png`。
- 每步图表补齐（chart counts on real QA gated run）：
  - 新 `backend/internal/jobs/feature_overview.go` + `GET /api/runs/{id}/
    feature-overview?polarity=`（consensus 解析；RT×m/z 24×18 heatmap 网格、
    per-sample detected/median/summed intensity、detection completeness、
    limitations）→ `LiveFeatureOverview.vue` 3 charts + 4 cards。
  - `qc_assessment.go` summary 新增 `correlation_matrix`（全部样本 log1p
    Pearson）、`detection_completeness`、`blank_ratio_histogram`；新
    `qc_extra.go` 在 `GetQCAssessment` 对旧 summary 缺失字段按 consensus
    现算补齐（不改文件/hash）；`WorkbenchQcStep.vue` 增加相关矩阵 heatmap、
    completeness 柱图、blank ratio 柱图（每极性共 4 charts）。
  - 新 `LiveAssociationOverview.vue`（2 charts: 按样本 MS2 outcome 堆叠
    unique/shared/ambiguous/no_feature/no_precursor + assignment rate by role）
    挂 Step4（+共享 LiveRunResults = 4 charts）。
  - 新 `LivePairingCharts.vue`（evidence-class doughnut、pair status bar、
    mirror outcome bar）挂 Step5（+共享 LiveRunResults = 7 charts）。
  - `LiveNetworkView.vue` 新增 `Edge status mix` chart（STEP6 3 network chart
    + graph canvas）。
  - `LivePathwayPanel.vue` 新增 enrichment bubble（fold log 轴 vs −log10FDR，
    size=hits，orange significant）与 foreground KEGG compound pathway
    coverage bar（pathway 共 3 charts）。
  - `WorkbenchDesignStep.vue` 新增 Sample design（role×polarity 堆叠）与
    Batch & injection sequence（有 injection order 用顺序条，否则文件大小
    按 role；修复 script 中 props.samples 引用）2 charts。
  - 共享 `LiveRunResults` 原有图表在后续步骤继续可见；总计评测：
    Step1 2、Step2 4、Step3 4、Step4 4、Step5 7、Step6 4（含 graph）、
    Step7 3 annotation + 3 pathway（accepted curation 后）。
  - 仍仅 legacy fixture 有的历史图（调参 pilot bars、stored mock EIC/A-B MS1
    traces、label probability scatter、KEGG functional category/Sankey、
    ClassyFire）未伪造；live 图表均为真实存储产物。
- 验证：
  - `go test ./...`、`go vet ./...` 通过；`bash web/build.sh` 30 tests pass +
    dev/release builds + isolation scan OK。
  - Playwright 1440×1000 真 gated QA run（29-sample demo，native OpenMS）逐
    步 run/approve：进度条实时更新；Step chart counts 如上全部 render；0
    console/page errors（修复 DesignStep props.samples bug 后 design 2 charts）；390
    `scrollWidth=clientWidth=390`、charts 渲染、0 error。截图
    `qa-tools/shots-redesign/{new-font-design-1440,progress-features-1440,
    charts-features-1440,charts-qc-1440,charts-association-1440,
    charts-pairing-1440,charts-network-1440,charts-annotation-pathway-1440,
    charts-mobile-390}.png`；脚本 `qa-tools/charts-progress-font-ui.mjs`。
  - QA 自己创建的 gated run 已 DELETE；**未删除**之前已存在的 gated run
    `run-20261225-025952-fb7`（已到 ms2_association review_required）和
    demo 项目当前 29 个样本（可能是用户测试数据）；QA 后 reviews 0。
  - API 最新 binary 已重启在 0.0.0.0:8080，token 不变（build root
    `api-live.token`）；旧 run 的 QC summary 通过 `qc_extra.go` 读取时
    也会补出新图表数据，旧 run 无需重算。
- 文档：新增 `docs/workbench-progress-charts-font-20261225.md`；更新
  NEWS/roadmap/backend+web README/design master。
- 注意：`font-preview.html` 在 build root `font-preview/` + `web-dist/` 是未
  跟踪构建产物；变更字体依赖后已更新 package-lock 并 `npm ci` 通过。

## 2026-12-25 批量 mzML 上传 + Sample Information Wizard + 字体预览

- 用户反馈三项：① Live Workbench 标题字体不好看，需要几个预览方案供选择；
  ② 上传只能单文件、设置 sample info 太麻烦，应支持多选批量上传 + 上传后
  widget 设置 sample info + 可直接上传 sample_info 表 + 自动扩展自定义列 +
  injection order / batch；③ Register local mzML path 是否冗余。
- 已实现（commit 待提交）：
  - `WorkbenchDesignStep.vue` 重写：去掉单文件表单与本地路径注册 UI；新增大
    dropzone/多选文件 input（multiple），待上传列表/总大小、2 并发上传队列、
    每文件状态（Queued/Uploading/Uploaded/Failed + 错误）、进度条、Retry
    failed、Dismiss、自动删除/跳过非 mzML/已存在 sample；上传完成后自动读取
    `listSamples` 并打开 `SampleInfoWizard`（新上传行高亮 new）。文件名启发式：
    QC/BK/C12/C13/mock/label/standard 角色 + pos/neg 极性；preliminary metadata
    由 header 传入上传。项目样本表新增 Batch、Injection、所有自定义列。
  - 新 `SampleInfoWizard.vue`（Teleport 模态、桌面/移动响应式）：
    CSV/TSV sample_info 上传（parse + 按 sample_id/filename 匹配，别名列映射，
    额外列自动加入 custom columns；显示 matched/unmatched/warnings）；下载
    template CSV；手动表格（Select all/行 checkbox/bulk Role·Polarity·Group·
    Batch 应用/sequential injection order/+ Add column/remove column/Reference
    radio/校验/错误展示）；保存调用 batch API，随后 PATCH project reference；
    已有样本可点 Edit sample information 重新打开。
  - 新 `web/src/workbench/sampleInfo.js` 纯函数：文件名角色/极性推断、
    CSV/TSV 解析（引号/分隔符/别名/额外列/injection/reference）、draft 合并、
    template CSV；`web/test/sample-info.test.mjs` 4 tests。
  - 后端 sample 模型新增 `InjectionOrder`、`Batch`、`Metadata map[string]string`；
    SQLite/PostgreSQL migration 给 samples 加 `injection_order`/`batch`/
    `metadata_json`（`addColumnIfMissing` 忽略已有列）；Store scan/insert/事务
    `UpdateSamples`；`Manager.UpdateSamples` 先整体校验（角色/极性/normalized/
    group/order/batch/metadata 保留字段、reference 不能 blank、最终状态
    normalized 唯一、未知样本）再事务更新；`PATCH /api/projects/{id}/samples`
    与 `PATCH /api/projects/{id}/samples/{sampleId}`（`projects_api.go` +
    `server.go`）；`api.js` `batchUpdateSamples`/`updateSample`。
  - manifest & design-lock sample 带入 injection_order/batch/metadata（omitempty），
    新 gated analysis 的设计锁会快照这些信息（已有 run 不变）。
  - 测试：`sample_info_test.go`（持久化/默认 group/批量失败原子性/重复
    normalized 409/参考样本 blank/保留字段/负 order/未知 sample/manifest &
    design lock 包含 metadata）；`TestBatchUpdateSamplesAPI`（批量+单条
    PATCH 200/400/409）；Go `test ./...`/`vet ./...` 通过；web tests 26→30
    pass；dev/release build + release isolation scan OK。
  - Register local mzML path：UI 完全移除；API `POST /projects/{id}/samples`
    与 backend tests/CLI 保留给服务器/自动化场景（原始文件已在本机/挂载盘时
    避免浏览器重复上传）；桌面单用户流程中它仍复制进受管存储，确实冗余所以
    不再出现在 UI。已向用户解释。
  - 真实浏览器 QA（1440 & 390，`qa-tools/upload-wizard-ui.mjs`）：新建临时
    项目一次选择 5 个 mzML → 全部成功/启发式 correct → wizard 自动打开 →
    上传 sample_info.csv（5 匹配 + 1 未匹配忽略）→ 自动添加 treated/plate、
    injection 1..5、Batch A/B、reference QC_01 → 手加 operator 列 + 填值 +
    选中行 bulk group QA POS → 保存 → 表格显示全部字段 → Edit 重开保持 →
    390 无页面横向溢出（modal 362、table wrapper 334/1223 内部滚动）、0
    console/page errors；临时项目已通过 API 删除；demo 项目未改。
    截图 `qa-tools/shots-redesign/{sample-wizard-uploaded-1440,sample-wizard-
    imported-1440,sample-wizard-mobile-390,design-upload-wizard-saved-1440}.png`。
- 字体预览（等用户决定，不要先改 app 字体）：
  `~/Library/Caches/IsoMetAtlas-build/macos-arm64/font-preview/font-preview.html`
  并复制到 `web-dist/font-preview.html` + `web-dist/font-preview/fonts/`，
  办公室浏览器打开 `http://127.0.0.1:8080/font-preview.html`（static 无需
  token）；5 个方案：Current(Fira Sans+Fira Code)、A Inter+JetBrains Mono、
  B Manrope+JetBrains Mono、C IBM Plex Sans+IBM Plex Mono、D Newsreader serif
  headings + Inter UI + JetBrains Mono；字体 packages 在 build root 用
  `npm install --no-save` 装了（未改 package.json/lock）。截图
  `qa-tools/shots-redesign/font-preview-1440.png`。用户选 A/B/C/D 或混合后
  再安装 fontsource 依赖、改 tokens/标题样式、重跑 QA。
- 运行状态：API 最新 binary 在 `0.0.0.0:8080` 带 token（token 文件 build root
  `api-live.token`），dev `web-dist` 最新；preview 4173 仍 127.0.0.1（旧）。
- 文档：新增 `docs/batch-sample-upload-20261225.md`；更新 NEWS/roadmap/
  backend README/web README。
- 注意：`web/build.sh` 会重写 `web-dist`，运行后要把 build root 的
  `font-preview/font-preview.html` 和 `font-preview/fonts/` 重新复制回
  `web-dist`（或直接从 build root preview 服务）以保持预览 URL。
- 待办：用户选字体；sample metadata 如有需要后续可进 Review Pack/summary
  展示（目前 manifest/design lock 已包含）；其它外部阻塞项同前。

## 2026-12-25 P3：Live pathway over-representation（annotation 后功能层）

- 先同步状态：接手时发现另一会话已把 7 个本地提交（Feature Explorer、QC
  filter presets + pairing、review pack、project/run deletion、bulk review +
  macOS app/DMG、API token auth、移除 GWAS Studio 引用）做完；全部通过
  `go test`，已推送远端（`e284ab6..f1673c8`）。
- 本轮新增 P3：post-annotation、只读 pathway ORA，不改 7 步 gated workflow。
- 后端（`backend/internal/jobs/pathway.go` + `pathway_test.go`）：
  - `GET /api/runs/{id}/pathway?polarity=`（`step_views_api.go` + `server.go`）：
    - 输入 = 最新 succeeded `library_match` job 对应候选 + 该 run/polarity
      `library_reviews` 中 `decision=accepted` 的条目；pending/rejected/deferred
      不进 foreground。
    - compound 候选取 `library-compounds-candidates.csv` 的 `kegg_id`（fallback
      library compound metadata）；spectrum 候选取 `library_compound_id`，从 job
      request `spectra` 同目录 `library-compounds.tsv` 的 metadata 映射 kegg_id；
      接受条目按 `C\d{5}` 规范化并去重；无 KEGG/不在 map background 的接受条目计数
      + warning（unmapped）。
    - pathway map TSV 列 `pathway_id,pathway_name,compound_id,compound_name`；
      background=map 全部唯一化合物；每条 pathway 做 hypergeometric upper-tail
      （log-gamma + log-sum-exp 稳定实现），对全部 tested pathways 做 BH FDR；
      expected = n*K/N, fold = k/expected；按 p asc、hits desc、id 排序；
      FDR<0.05 为 significant。返回 `available,map,source,summary,foreground,
      enrichment,top_pathway,warnings,boundaries,message`；未知 run 404；无 job/
      无 map 返回 200 `available:false+reason`；both polarity run 需指定 polarity。
    - 配置：`Config.PathwayMapPath`、CLI `--pathway-map` / env
      `ISOMETATLAS_PATHWAY_MAP`；为空时按 `--library-dir/pathways/
      kegg-gmx-pathway-compound-map.tsv`、`--library-dir/kegg-gmx-pathway-compound-map.tsv`、
      `--library-dir/pathway-map.tsv` 自动探测。**KEGG-gmx 映射不打包进 repo**
      （KEGG academic license）；本机 cache 从旧 handoff
      `03_Analysis_Artifacts/libraries/MetMiner-KEGG-gmx-ms1-001/
      kegg_gmx_pathway_compound_map.tsv` 复制到
      `~/Library/Caches/IsoMetAtlas/libraries/pathways/kegg-gmx-pathway-compound-map.tsv`
      （106 pathways / 1308 compounds，约 11 MB）。部署/桌面：`deploy/entrypoint.sh`、
      `deploy/docker-compose.yml` env、`packaging/macos/launcher.sh` 在 env 非空时
      透传 `--pathway-map`。
- 前端：
  - 新 `web/src/workbench/LivePathwayPanel.vue`，嵌入 LiveWorkbench Step7
    `LiveLibraryReview` 与 `LiveLibraryRelease` 之间：
    卡片（accepted/mapped、unique KEGG、background 1308/106、significant/tested）、
    Top10 `-log10(FDR)` ECharts 横条（显著橙色）、foreground 化合物列表、可搜索/
    FDR-only/分页 20 的 pathway 表（hits/pathway size、expected、fold、p、FDR、
    hit compounds）、boundaries/details；空/不可用态解释缺 job 或缺 map；双极性
    run 有 polarity 选择；Refresh ORA。
  - `api.js` 加 `getRunPathway`；`LiveWorkbench.vue` 导入 panel、`pathwayRefreshKey`
    + `onCurationUpdated()`（review `updated` 时 bump key 并刷新 run artifacts）；
    `LiveLibraryReview.vue` 单条 accept/reject/defer 与 bulk 成功后也 `emit('updated')`
    （之前只在开始/重试 job 时发），所以 curation 操作会自动刷新 pathway。
  - ChartCard 使用 `chart-aria-label` prop。
- 验证：
  - Go：`go test ./...` 通过（新增 hypergeom/BH 数值、spectrum metadata 映射、
    compound 映射、unmapped、不可用状态、API 404）；`go vet ./...`。
  - Web：`bash web/build.sh` 26 tests pass；dev + release build + release
    isolation 扫描通过。
  - 真实 legacy run `run-20261224-073708-e5e`（MoNA+KEGG-gmx 旧输出）：用 bulk API
    accepted 8 个 diterpenoid 通路相关化合物 → 8 unique KEGG、106 tested、
    1 significant：Diterpenoid biosynthesis p 5.06e-14 / FDR 5.36e-12；QA 后已删
    这 8 条 reviews（保留 legacy run 原样）。
  - 真实 gated QA run `run-20261224-162003-82d`（native OpenMS 3.6.0，API 逐步
    run/approve 到 Step7 review_required，MoNA annotation）：bulk accepted 2 个
    共享 KEGG（C00026/C00042）→ 2 unique、106 tested、12 significant，top
    Citrate cycle p 1.79e-4 / FDR 7.69e-3。Playwright 1440：panel cards、20 行/
    页、chart canvas、2 foreground rows、search `gmx00904`→1 行、FDR-only→12行、
    Refresh 恢复 20 行，0 console/page error；390：`scrollWidth=clientWidth=390`，
    panel 362px，表 wrapper 308/760 内部滚动，canvas 存在，0 error。截图/脚本：
    `qa-tools/shots-redesign/pathway-{panel-1440,panel-mobile-390,workbench-1440}.png`、
    `qa-tools/pathway-ui.mjs`、`pathway-ui.out`。
    QA gated run 已用 `DELETE /api/runs/{id}` 删除；store 清回 0 workflow runs /
    0 reviews / 0 releases；旧 demo 项目未变。
  - 运行状态：最新 API binary 在 `127.0.0.1:8080`（自动发现 cache pathway map），
    preview 4173 服务 dev web-dist；Build root 同前。
- 文档：新增 `docs/pathway-enrichment-20261225.md`；更新 NEWS/roadmap/
  backend+web README/live-workbench doc。
- 剩余边界（未做，按优先级）：独立外部 benchmark 的 calibrated FDR/RT +
  multi-project validation（需要外部数据）；Docker Compose/PostgreSQL 全栈
  build/up 实跑（当前环境无 compose plugin/registry）；Developer ID 签名/公证
  (需 Apple 证书) 与 Windows 打包（需 Windows）；AI 摘要政策（只保留确定性
  summary，未引入生成式内容）；可选 pathway per-pathway detail/cross-run views。
  pathway map 需用户自备（KEGG 许可）。

## 2026-12-25 可选 API token 认证（单共享密钥，非多租户）

- 后端 `backend/internal/api/auth.go` + `server.go`：
  - `api.New(manager, webDir, api.Options{APIToken: token})`；CLI `--api-token`
    / env `ISOMETATLAS_API_TOKEN`，空值保持本机/受信网络无认证默认行为。
  - 开启后 public：静态壳 `/` + `/api/health` + `/api/auth/status` +
    `/api/auth/login` + `/api/auth/logout`；其余 `/api/*` 需
    `Authorization: Bearer <token>` 或登录生成的 `isometatlas_session`
    cookie；无效返回 401 + `WWW-Authenticate: Bearer`。
  - 登录：token 用 SHA-256 + `subtle.ConstantTimeCompare` 比较；成功生成
    32 字节随机 hex session（内存 map，30 天 TTL，重启失效；登录时清理过期），
    设置 HttpOnly + SameSite=Strict + Path=/ cookie，检测 TLS 或
    `X-Forwarded-Proto: https` 时加 Secure；错误 token 401 `invalid API
    token`；空 token 401；坏 JSON 400。Logout 删除服务端 session + 清 cookie。
  - CORS localhost:5173 现在允许 `Authorization` 和
    `Access-Control-Allow-Credentials: true`；OPTIONS 在 auth 之前（cors 外层）。
- 前端 `web/src/components/AuthGate.vue`：包装 App.vue 的 live 路由与
  ReleaseApp.vue 的 LiveWorkbench；onMounted `GET /api/auth/status`；需要
  认证且无 session 显示 token gate（password input、空时 Continue 禁用、
  错误显示 `invalid API token`）；成功后不存 token、清空输入；开启认证时右下角
  浮出 Sign out；失败/网络错误有 Retry；`api.js` 加 `credentials:'include'` +
  `authStatus/login/logout`。
- 部署集成：`deploy/entrypoint.sh` 非空 `ISOMETATLAS_API_TOKEN` 加
  `--api-token`；`deploy/docker-compose.yml` 透传 env；`packaging/macos/launcher.sh`
  用 `set --` 透传可选 token（空=无认证）；deploy/backend/web README 更新。
- 测试：`auth_test.go`（默认 disabled、保护/公开路由、401 challenge、错/空
  token、Bearer、cookie 属性、cookie session CRUD、logout 后旧 cookie 失效、
  CORS preflight credentials+Authorization）；`go test ./...`、`go vet ./...`
  通过；`bash web/build.sh` 26 tests pass，dev+release 构建与 isolation 扫描通过。
- 真实 QA（`--api-token qa-token-2026`，18081，临时空 data dir）：
  curl 无 token 401/`authentication required`，Bearer 200；1440 浏览器
  gate heading `IsoMetAtlas requires an API token`、无 sidebar、空 token
  Continue disabled；错误 token 显示 `invalid API token`；正确 token 后
  sidebar+Sign out，cookie `isometatlas_session` len 64
  httpOnly/SameSite Strict/Path=/，body 不含 token，/api/projects 200；
  reload 保持登录；Sign out 后回 gate + 401；错误 token 产生 2 条预期
  Chrome 401 resource console 条目，无 page error；390 gate
  `scrollWidth=clientWidth=390`、card 362、input 12px、0 error；
  QA script/output/shots：`qa-tools/auth-ui.mjs`、`auth-ui.out`、
  `shots-redesign/auth-login-{1440,mobile-390}.png`、`auth-workbench-1440.png`；
  QA 临时目录和 API 已清理。
- 文档 `docs/auth-token-20261225.md`；更新 NEWS/roadmap/HANDOFF/
  deploy README/web README/backend README；打包 app 已用 auth 后 binary/web +
  新 launcher 重建（app 327 MB / DMG 121 MB），带
  `ISOMETATLAS_API_TOKEN=packaged-token-2026` headless 冒烟：无 token projects
  401、Bearer 200、auth status required/not authenticated、`/` 200 且 bundle
  含 gate 文案；SIGTERM 后端口释放、临时目录删除。
- 边界：这是单一共享密钥认证，不是多租户/用户账户/RBAC/OIDC；无速率限制/
  session 持久化；桌面默认仍无 token；TLS 由反向代理负责，公网需 HTTPS。

## 2026-12-24 P2：bulk curation UX + macOS .app/DMG 打包

- **Bulk curation UX**：
  - 后端 `POST /api/runs/{id}/curation/bulk`（`Manager.BulkSaveLibraryReviews`）：
    同一 polarity/candidate_type 下 1..500 items 批量 upsert accept/reject/defer，
    共用 note/reviewer；先全量校验（feature_index、spectrum id / compound id+
    adduct、重复 candidate key 拒绝 400、note/reviewer 长度、decision、空 items/
    超 500）；`Store.SaveLibraryReviews` 单事务 upsert；返回
    `{run_id,polarity,candidate_type,decision,updated,reviews}`；未知 run 404。
  - `LiveLibraryReview.vue`：表格 checkbox 列 + 页头全选；bulk bar（选中计数
    /Select page、共享 note、Accept/Reject/Defer selected (N)、Clear）；分页/
    类型/polarity/过滤变化清空选择；成功后 in-place 更新行设计/计数/reviews，
    notice `${updated} candidate(s) marked ...`；reviewer 复用 Export panel
    输入；单行按钮通过共享 `applySavedReviewToRow` 逻辑未变。
  - 测试：`TestBulkSaveLibraryReviews`（reject/upsert accept/compound defer/
    校验错误不落库/未知 run）；`projects_api_test.go` 增加 bulk 200/empty 400。
  - 真实 QA（gated run `run-20261224-154750-cd2`，API 创建 7 步，QA 后通过
    `DELETE /api/runs/...` 清理）：选 2 行 rejection→`2 candidates marked
    rejected · note: bulk UI QA rejection.`，行状态/计数更新（0 accepted /
    2 rejected / 831 pending），API 返回对应 2 rejected reviews；select-all
    50 行 → Accept selected (50)，Clear 清空；compound tab 选 1 行 defer→
    `1 candidate marked deferred · note: compound bulk QA defer.`，API 3 条
    reviews；桌面/390 均 0 error，390 `scrollWidth=clientWidth=390`、bulk bar
    306px、3 按钮/50 checkbox 可见。
  - 文档 `docs/bulk-review-20261224.md`；QA 脚本/截图 `qa-tools/bulk-review-ui.mjs`、
    `bulk-review-ui.out`、`shots-redesign/bulk-review-*.png`。
- **macOS .app + DMG 打包**：
  - 新 `packaging/macos/build_app.sh` + `packaging/macos/launcher.sh`：
    `build_app.sh` 从 build root 取 `bin/isometatlas-api`、`bin/imat-engine`、
    `web-release-dist`，从 `--openms-root`（默认
    `~/Library/Caches/IsoMetAtlas/openms-3.6.0`）取 native OpenMS，加
    `configs/relations`、LICENSE/THIRD_PARTY_NOTICES/README、OpenMS bundle
    全部 license/notice（`share/OpenMS/LICENSES`、`THIRDPARTY`、
    `THIRD-PARTY-NOTICES.txt`、`share/licenses`）、sips/iconutil 生成
    app-icon.icns；拒绝 dev web build（`/src/main.js`）和 legacy fixture
    markers；默认 ad-hoc codesign、hdiutil 生成 UDZO DMG；支持
    `--build-root/--openms-root/--output-dir/--no-dmg/--skip-sign`。
    Synology 上 `ditto` 对 `configs/openms/README.md` 会超时，因此 repo 小文件
    改用 rsync/cp 且只打包运行所需的 `configs/relations`。
  - launcher：native API + 内置 OpenMS/engine/web/configs，`127.0.0.1:18765`
    （可 `ISOMETATLAS_DESKTOP_PORT` override），默认数据目录
    `~/Library/Application Support/IsoMetAtlas` + 空 `libraries/`（无 demo
    seed），日志 `api.log`，轮询 `/api/health` 后 `open` 浏览器
    （`ISOMETATLAS_NO_BROWSER=1` 可禁用），trap EXIT/INT/TERM 停止 API。
  - 验证：`bash -n` 通过；`ISOMETATLAS_BUILD_ROOT=... bash
    packaging/macos/build_app.sh` 10.7s 成功产出
    `dist/IsoMetAtlas.app`（327 MB）+ `dist/IsoMetAtlas-0.1.0-arm64.dmg`
    （120 MB）；`hdiutil verify` checksum VALID；Info.plist version 0.1.0 /
    bundle id `org.isometatlas.app`；licenses/configs/icon 存在；ad-hoc
    `codesign -dv` `Signature=adhoc`，非 deep verify valid（`--strict --deep`
    在本机会打印 spurious "No such file or directory" 但 exit 0）；headless
    launcher 启动测试：health ok v0.1.0、`/` 200 title IsoMetAtlas、
    `/api/projects` → `{"projects":[]}`、SIGTERM 后 launcher/API 退出、
    18765 端口释放；临时 QA data 已删。构建产物在 build root `dist/`，不进 Git。
  - 文档 `docs/desktop-packaging-20261224.md`；更新 `packaging/macos/README.md`、
    `THIRD_PARTY_NOTICES.md`（native OpenMS license 树 + ECharts/Phosphor/
    Fontsource 实际依赖）。
- 其他：
  - 更新 NEWS、roadmap（M5 bulk review done / M6 app+DMG done，Developer ID
    notarized installer 仍待）、web/backend README、THIRD_PARTY_NOTICES。
  - 8080 API 最新 binary + dev `web-dist`（PID 8635）；QA gated run 已清理，
    仅保留 demo project + legacy run `run-20261224-073708-e5e`。
  - PostgreSQL runtime QA：启动 Colima + 缓存镜像
    `docker.m.daocloud.io/library/postgres:16-alpine`（127.0.0.1:55432），用最新
    API binary + `--db-url`（18080 + 临时 data-dir）验证 health、初始 projects 空、
    POST/GET/DELETE project、psql 直接查到项目行、schema 自动迁移 9 张表；QA 后
    kill API/remove 容器/删临时目录。详情 `docs/postgres-runtime-qa-20261224.md`。
  - Docker/PostgreSQL compose 实跑仍未完成：该环境 Docker CLI 无 compose
    plugin（`docker: unknown command: docker compose`、无 `docker-compose`）；
    `docker pull node:22-bookworm-slim` Docker Hub dial timeout（30s），
    Dockerfile 基础镜像无缓存；因此 `docker compose up -d --build` 记为
    NOT VERIFIED；`docs/postgres-runtime-qa-20261224.md`。QA 后已 `colima stop`
    恢复原状态（之前 Stopped）。
- 剩余 unresolved：Developer ID 签名/公证的正式桌面安装包（Windows 打包）、
  PostgreSQL compose 实际 build/up 验证、auth/多租户、AI 摘要占位政策、
  独立外部 benchmark 的 FDR/RT 模型验证、multi-project validation。

## 2026-12-24 P2：项目/run 删除 API + UI

- 范围：支持安全删除单个 analysis run 或整个 project（DB 行 + 受管目录/日志），
  Live Workbench 侧栏提供确认式删除入口。
- 后端：
  - `DELETE /api/runs/{id}`（`Manager.DeleteRun`）：删除 run 目录、job logs、
    `workflow_events/workflow_steps/workflow_runs/library_reviews/jobs(run_id)/
    runs(id)`；返回 `{deleted, run_id, run_dir_removed, jobs_deleted,
    referencing_releases}`。
  - `DELETE /api/projects/{id}`（`Manager.DeleteProject`）：先 preflight 校验
    所有 run 的 active blockers 与路径，再删除所有 run 目录/logs + 项目目录
    `projects/<id>/`（含 mzml 拷贝）并事务删除 runs/jobs/samples/projects 行；
    返回 `{deleted, project_id, project_name, runs_deleted, jobs_deleted,
    referencing_releases}`。
  - 保护：run.status queued/running、jobs queued/running、workflow step
    running、manager cancels 中的 run 一律 409；路径必须 resolve 后位于
    `--data-dir` 内且不等于 data root（symlink 解析），否则 409 且不删任何东西；
    未知 run/project 404；文件删除失败时不删 DB 行；所有行删除用单事务
    （SQLite + PostgreSQL `s.q` placeholder 适配）。
  - 不修改/不删除不可变 `library_releases`，仅在响应中计数
    `referencing_releases`。
  - 新 `store_delete.go`（`DeleteRunRecords` / `DeleteProjectRecords`）+
    `deletion.go` + `deletion_test.go`；`workflow_api_test.go` 末尾新增
    DELETE run/child/project + 404 断言。
- 前端：
  - `LiveWorkbench.vue` 侧栏 Project block: `New project` 旁 `Delete project`；
    Analysis block: `New gated analysis` 旁 `Delete analysis`（running 时
    disabled + title）；均为红色 `.danger-link`；`window.confirm` 明确提示删除
    samples/runs/jobs/workflow/artifacts 且保留 immutable releases。
  - 删除 run 后清 storage/workflow、重载项目、选下一个 gated run（或空）、
    notice `Deleted analysis ... (N jobs, M referencing releases kept)`；删除
    project 后清 storage、重载 projects、选第一个剩余项目，notice
    `Deleted project "<name>" (N runs, M jobs)`；API 错误（如 active job）走
    现有 error banner。
  - `api.js` 新增 `deleteProject` / `deleteRun`。
- 验证（本机 macOS build root）：
  - `go test ./...` / `go vet ./...` pass；`bash web/build.sh`：26 tests pass，
    dev+release build + release isolation scan OK。
  - 单测覆盖：run 删除清目录/log/workflow/review/job 且保留 project 与
    release；running job / running workflow step 409 且保留文件/行；data-dir 外
    路径拒绝且外部文件保留；project 删除清 2 runs + sample + projectDir、
    保留 release、未知 id 404；API 测试 DELETE old/child run/project + 404。
  - 真实浏览器 QA（临时项目 `Delete QA project` 2 样本 + gated run，经 API
    创建、Playwright 1440×1000 在 UI 删除）：确认弹窗文案捕获；Delete
    analysis→notice/run 404/run 目录删除/run selector 清空/链接隐藏；Delete
    project→notice/project 404/project 目录删除/UI 回到 `Native OpenMS 4-run
    demo`；0 console/page error；390×844 `scrollWidth=clientWidth=390`、
    Delete project 可见、0 error；QA 后 API 仅剩原 demo project + legacy run。
  - QA 脚本/截图：`qa-tools/delete-ui-*.mjs`、`delete-ui.out`、
    `shots-redesign/delete-{buttons-1440,after-1440,mobile-390}.png`。
  - 8080 API 运行最新 binary + dev `web-dist`（PID 3928）；临时 QA 项目已由 UI
    删除，无残留。
- 文档：新增 `docs/project-run-deletion-20261224.md`；更新 NEWS/roadmap/
  backend+web README/live-workbench doc。
- 下一步（P2 剩余）：桌面安装包（用 `web-release-dist`，macOS dmg）、
  PostgreSQL compose 实际 build/up 验证（当前 colima/docker daemon 未运行）、
  auth/多租户、AI 摘要占位、独立 benchmark FDR/RT 模型、bulk review UX。

## 2026-12-24 P2：确定性 audit/review pack 导出

- 范围：新增可下载、可复现的 run 审计/复核 ZIP 包，并提供 Live Workbench
  下载入口。
- 后端（`backend/internal/jobs/review_pack.go`）：
  - `GET /api/runs/{id}/review-pack`：
    `Content-Type: application/zip`，
    `Content-Disposition: attachment; filename="isometatlas-review-pack-<runID>.zip"`；
    未知 run 404；gated 与 legacy run 都可导出。
  - 14 个 entry：`README.txt`、`manifest.json`（schema 1.0 / run identity /
    每个 content file 的 bytes+SHA-256 / boundaries）、`checksums.sha256`、
    `summary.md`（确定性模板摘要，无 AI/无生成时间）、`run.json`（run+project）、
    `workflow.json`（gated 时 workflow view+events；legacy marker）、`jobs.json`
    （按 created_at/id 排序）、`results.json`、`qc.json`（含 applied filter
    summaries）、`features-summary.json`（trimmed summary/artifacts/warnings）、
    `pairing-summary.json`（trimmed counts/summaries）、`curation-reviews.csv`
    （按 polarity/type/key/updated_at 排序）、`curation-summary.json`、
    `library-releases.json`（引用该 run 的 release）。
  - 确定性：zip entry 按名字排序、固定 Modified=1980-01-01T00:00:00Z、mode
    0644、固定 entry 顺序；无 wall-clock 字段；encoding/json map key sorted；
    jobs/reviews/releases 显式排序；Feature Explorer/pairing 仅保留 summary，
    不包含分页行/临时筛选状态。相同未变状态重复构建/下载 byte-identical。
  - `summary.md` 当前是确定性模板（明确写 “deterministic … no generative AI
    text”）；AI 摘要占位仍留待后续政策确定。
  - 测试：`review_pack_test.go`（legacy fixture 重复一致/manifest+checksums/
    固定 1980 timestamp/summary/curation CSV/QC unavailable/legacy marker/追加
    QC+filter 后体现；gated fixture workflow/approval/events/reviewer）+
    `workflow_api_test.go` API 下载/zip 校验/重复 byte-identical/404。
- 前端：
  - `LiveWorkbench.vue` step header card actions 增加 **Review pack** 下载链接
    （`api.reviewPackUrl(workflow.run_id)`，带 `download`，位于 Refresh
    workflow 旁）及 `PhDownloadSimple` icon、`.step-header-actions` flex wrap；
  - `api.js` 新增 `reviewPackUrl`。
- 验证（本机 macOS build root）：
  - `go test ./...` / `go vet ./...` pass；`bash web/build.sh`：26 tests pass，
    dev+release build + release isolation scan OK；release JS 包含 Review pack
    文案。
  - 真实 legacy run `run-20261224-073708-e5e`：包 12,759 bytes / 14 entries，
    两次 curl SHA-256 完全一致（`0cfa4fde…a895853`）；独立 Python 校验
    manifest files 与 checksums 全通过；summary 计数与 Feature Explorer 一致
    （62,287 features、4,319 MS2、19,239 pairs、46,900 network-edge features）。
  - 真实 gated QA run `run-20261224-153323-af2`（QA 后已清理）：Playwright
    1440/390 点击 Review pack，下载 `isometatlas-review-pack-run-20261224-153323-af2.zip`
    （17,096 bytes / 14 entries）；workflow doc 含 7 个 approved steps + 22
    events；manifest checksum 校验通过；hash 保持 `#/workbench`；桌面/移动
    0 console/page error；390px `scrollWidth=clientWidth=390`、链接可见。
  - QA 脚本/截图/下载包：`qa-tools/review-pack-ui.mjs`、
    `review-pack-ui.out`、`review-pack-ui.zip`、
    `shots-redesign/review-pack-{1440,mobile-390}.png`。
  - QA gated run 及其 jobs/workflow/events/logs 已清理；保留 legacy run；
    8080 API 运行最新 binary + dev `web-dist`（PID 99803）。
- 文档：新增 `docs/review-pack-20261224.md`；更新 NEWS、roadmap、backend/web
  README、live-workbench doc。
- 下一步（P2 剩余）：桌面安装包（用 `web-release-dist`，macOS dmg）、
  PostgreSQL compose 实际 build/up 验证、auth/多租户、项目/run 删除 UI、
  AI 摘要占位（先定确定性证据与审核政策）、独立 benchmark FDR/RT 模型、
  bulk review UX。

## 2026-12-24 P1 收尾：QC 过滤预设 + pairing 逐步视图

- 范围：完成 P1 剩余两项——参数化 feature 过滤预设（此前 QC 只评估不删
  feature）与更深的 QC/pairing 逐步视图。
- 后端过滤引擎（`backend/internal/jobs/consensus_filter.go`）：
  - Go 版 `scripts/filter_consensus.py`：11 个 preset（与 Python 同名同阈值：
    `full/labeled/labeled-no-blank/labeled-qc/labeled-qc-no-blank/
    labeled-qc-ratio/labeled-qc-no-blank-int25/bio-qc/bio-qc-no-blank/
    c12-no-blank/c12-qc-no-blank`，后两个标记 legacy-only），支持显式阈值
    override；blank featureXML 只取 featureList 直接子 feature，支持
    ISO-8859-1 声明（OpenMS 默认写法）。
  - `qc_assessment` step 接受 `params.filter = {preset, ...overrides}`；
    `full`/空为 no-op 不写过滤产物；非 full 写
    `qc/filtered/<pol>/{filtered-consensus.tsv, filter-audit.csv,
    filter-summary.json}`（审计含 input→output index 与每规则 pass flag）。
    `labeled-qc-no-blank-int25` 在 base-passing features 上算 q25，等价 Python
    两阶段。
  - `activeConsensusPath(run, pol)`：存在 filtered-consensus 时 downstream
    (`isotope_mirror`/`feature_network`/`annotation_release` 的 library match)
    与 Feature Explorer 都改用 filtered-consensus（Feature Explorer stamp 与
    artifacts `consensus_filtered` 同步更新）；原始 `consensus/<pol>.tsv`
    永不修改。QC step artifacts 在有过滤时包含 `qc/filtered` 目录，
    output hash/下游继承 hash 覆盖过滤产物。
  - 新 API `GET /api/runs/{id}/qc/filter-preview?polarity=&preset=`
    （不落盘预览；缺失 consensus/blank 返回 `available:false+reason`；full 走
    快速计数路径）；`GET /api/runs/{id}/qc` 新增 `filtered` map（applied
    filter-summary.json）；`qc-summary.json` 仍描述未过滤 consensus 并更新
    note/limits 说明。
  - 新 API `GET /api/runs/{id}/pairing?polarity=&q=&evidence_class=&
    pair_status=&mirror_status=&offset=&limit=`：读 isotope pairs + mirror
    join；支持搜索、evidence_class/pair_status/mirror_status 精确过滤、
    supported-first→clean→index 排序、分页（50/页，max 200）、counts；
    mirror 缺失时 available:true + mirror_available:false + warnings；pairs
    缺失 available:false。
  - 测试：`consensus_filter_test.go`（QCFraction/blank ratio+subordinate/
    ISO-8859-1/preset parsing/preview+apply/active consensus/downstream request
    paths/Feature Explorer filtered/full noop）、`pairing_view_test.go`
    （counts/sort/filters/search/page/missing mirror/pairs）；API 断言新增
    filter-preview & pairing endpoints。
- 前端：
  - 新 `web/src/workbench/qcFilterPresets.js`（11 个 preset 的 label/detail）。
  - `LiveWorkbench.vue`：QC 侧栏新增 `Feature filter preset` select
    （aria-label `QC feature filter preset`），`syncFormsForStep` 恢复
    `params.filter.preset`，`buildStepParams` 发送 `{filter:{preset}}`。
  - `WorkbenchQcStep.vue`：新增 QC filter preview 面板（在 QC 未跑时也显示）：
    applied chip（读 `qc.filtered`）、每 polarity 4 cards（preset/features/
    intensity floor/blank filter）、非零 drop-by-rule 横向 ECharts bar、
    Preview only 说明、effective thresholds details；侧栏改 preset 时预览
    更新（applied 不变，已 approved 需 Apply params as new revision）。
  - 新 `web/src/backend/LivePairingView.vue`（Step 5 isotope_mirror 下方）：
    4 张 cards、warnings、搜索（250ms debounce）、evidence/pair/mirror
    select、reset、50 行分页 14 列表格；390px table wrapper 独立横向滚动。
  - `api.js`：`getQcFilterPreview` / `getRunPairing`。
- 验证（本机 macOS build root）：
  - `go test ./...` / `go vet ./...` pass；`bash web/build.sh`：26 tests pass，
    dev+release build + release isolation scan OK。
  - 与 Python `filter_consensus.py` 在既有真实 62,287-feature run 上逐项一致：
    `labeled-no-blank` 50,309（dropped 11,978）；`labeled-qc-no-blank` 16,006；
    `labeled-qc-no-blank-int25` 12,004 / q25 830,779.96（两阶段一致）。
  - 真实 gated QA run（`run-20261224-152327-13d`，4 个真实 neg 样本，native
    OpenMS 3.6.0 + MoNA/KEGG-gmx；QA 后已清理）：QC 用 `labeled-no-blank`
    62,287→50,309，QC artifacts 含 `qc/filtered`；后面所有 downstream job
    request 的 consensus 均为 `qc/filtered/neg/filtered-consensus.tsv`；
    Feature Explorer `consensus_filtered:true`、total 50,309；pairs 17,548
    （clean 12,638 / candidate 4,910；status best 4,602 / candidate 10,818 /
    ambiguous 2,128；mirror 36 supported / 62 ambiguous-heavy / 14
    hypothesis-ambiguous / 182 weak / 524 rejected / 16,730 no_ms2）；network
    28,325 edges/50,309 nodes；library 629 spectrum / 7,462 compound rows。
  - Playwright 1440×1000：QC UI applied chip `62,287 → 50,309`、4 cards、
    drop chart canvas；侧栏改 `labeled-qc-no-blank` 预览显示 `16,006 of
    62,287 · dropped 46,281 (74.3%)`、applied 仍为 `labeled-no-blank`、
    revise 按钮存在；Features tab 显示 50,309；Pairing UI 初始 17,548 rows /
    50 rows，`supported` 过滤 36 行、`clean` 12,638、search `2447` 63 行
    （首行 2447→14211，cosine 0.735）、下一页 `51–100 of 17,548`；0 error。
  - 390×844：QC filter panel 与 pairing 均 `scrollWidth=clientWidth=390`
    （pair table wrapper 独立滚动），0 error。
  - release bundle 冒烟：QC applied+chart、pairing cards/rows 正常、无 legacy
    内容、0 error。
  - QA run/jobs/workflow/logs 已清理；保留 legacy run
    `run-20261224-073708-e5e`；8080 API 已切回最新 binary + dev `web-dist`
    （PID 96516）。
- 残留/下一步（P2）：
  - 确定性 audit/review pack 导出、AI 摘要占位（仅确定性证据后）、桌面打包
    （macOS dmg，用 `web-release-dist`）、PostgreSQL compose 实际 build/up
    验证、auth/多租户、项目/run 删除 UI、独立 benchmark FDR/RT 模型。
  - 过滤阈值仍是探索性候选证据预处理，不是 identity/FDR/library admission；
    以后可用 held-out 数据调参。

## 2026-12-24 P1 Feature Explorer（Feature Evidence）

- 范围：按 roadmap 推进 P1 Feature Evidence：逐 consensus feature 聚合
  consensus + MS1–MS2 assignment + isotope/mirror + network + library 注释 +
  人工审查，支持搜索/过滤预设/排序/分页，并提供 feature detail。
- 后端（`backend/internal/jobs/feature_explorer.go`）：
  - `GET /api/runs/{id}/features?polarity=&q=&preset=&annotation=&mirror=&network=&review=&sort=&min_detected=&offset=&limit=`：
    返回 summary 计数、artifacts 可用性、warnings、table（50/页默认，limit≤200）。
    支持 14 个 preset（ms2/spectrum/compound/annotated/unannotated/pair/
    clean_pair/unpaired/mirror_supported/network_component/network_edge/curated/
    accepted/rejected）、显式 annotation/mirror/network/review filter、
    min_detected、7 种 sort。
  - `GET /api/runs/{id}/features/{index}?polarity=`：返回逐 feature detail：
    consensus samples、isotope/monoisotopic、light/heavy pairs（含 mirror）、
    匹配 MS2 scans、network node/component/edges（截断标记）、library
    spectrum/compound candidates（截断标记）、curation reviews；空列表返回 `[]`。
  - 连接语义：`feature_index` = consensus `CONSENSUS` 行 0-based index；sample
    role/group 来自 `dataset-manifest.json`（MAP 文件名 stem 映射）；assignment
    scans 读取 `associate/assignments/{pol}/*.assignments.csv` 的 `best_owner`
    行，按 consensus sample 几何在 10 ppm / 5 s 内取最近 assignment feature，
    去重 (sample, scan)；pair 与 mirror 按 `light_feature_index|heavy_feature_index`
    连接；network nodes/edges/components；library 使用 latest succeeded
    `library_match` job（与 `/annotation` 一致）；reviews 来自 store。
  - 缺失后续步骤 artifact 时返回空证据 + warnings（不失败）；仅 consensus
    存在即可查看。
  - 单条 stamp cache（consensus/pair/mirror/network/library 文件 size+mtime、
    assignments 文件与 library job id）；真实 62,287 features 首次 ~0.52s，
    缓存 filter/detail ~0.01s。
  - 新测试 `backend/internal/jobs/feature_explorer_test.go`（4-feature fixture，
    summary/filter/preset/sort/page/detail/unavailable）；`workflow_api_test.go`
    增加 list/filter/detail/404/400/unknown-run API 断言。
- 前端（`web/src/backend/FeatureExplorer.vue`，接入 Live Workbench
  `features_consensus` Step 2，位于 `LiveRunResults` 下方）：
  - 6 张 summary cards、warnings details、搜索（250ms debounce）、preset/
    sort/min-detected/reset/refresh/polarity、50 行表格（10 列）与上一页/下一页；
  - 行点击加载 detail 并 `scrollIntoView`：per-sample 表、pair/mirror 表、
    MS2 scans 表、network node/edges 表、spectrum/compound candidates 表、
    curation reviews；partner feature 可点击跳转到其 detail；
  - 390px 下 summary grid 2 列、toolbar 单列，表格在自身 wrapper 内横向滚动。
  - `api.js` 新增 `getRunFeatures` / `getRunFeatureDetail`。
- 验证（本机 macOS build root）：
  - `go test ./...` / `go vet ./...` pass；`bash web/build.sh`：26 tests pass，
    dev + release build OK，release guard + `verify-release-dist: OK`。
  - 真实端到端 QA（native OpenMS 3.6.0 + MoNA/KEGG-gmx 库，4 个真实 neg 样本）：
    新建 gated run `run-20261224-150113-6e2` 经 API 跑完 7 步（features 10.3s，
    其余 0.3–1.2s；全部 review_required → approve → succeeded），Feature
    Explorer 真实数据：62,287 consensus features；4 assignment 文件 /
    10,514 scan links；4,319 with MS2；315 library spectrum（833 行）；
    6,556 compound（9,718 行）；18,737 pair features（14,748 clean）；
    276 mirror supported；46,900 network edge features（35,130 edges），
    129 in components；0 curated。
  - Playwright 1440×1000：6 cards、50 rows、pager `1–50 of 62,287`；
    preset `mirror_supported` + sort `annotation` → 276，首行 feature 1411
    （CITRATE，cos 0.980，14 scans，6 pairs，4 edges/2 core），detail 全部表
    有数据；`CITRATE` 搜索 17 行；`ms2` preset 4,319；0 console/page error，
    无 demo link；390×844 详情打开前后均 `scrollWidth=clientWidth=390`
    （内层 table wrapper 独立滚动），0 error。
  - release bundle（`web-release-dist`）冒烟：Feature Explorer 6 cards/50 rows/
    detail 3 表、0 error、无 legacy 内容。
  - QA gated run 及其 jobs/workflow/steps/logs 已清理；原有 legacy run
    `run-20261224-073708-e5e` 保留；8080 API 以最新 binary + dev `web-dist`
    运行；QA 脚本/截图在 build root `qa-tools/feature-explorer-*` 与
    `qa-tools/shots-redesign/feature-explorer-*.png`。
- 残留 / 下一步：
  - P1 未完成项：更深的 QC/pairing 逐步视图、过滤预设参数化（当前 QC 只评估
    不删 feature）；`docs/feature-explorer-20261224.md` 记录边界与 API。
  - assignment→consensus 是几何 lookup（可能被 tolerance 内多 feature 共享），
    detail 已显式注明，不是新的唯一归属；后续可考虑显示共享/冲突提示。
- 文档：新增 `docs/feature-explorer-20261224.md`；更新 `NEWS.md`、
  `docs/roadmap.md`、`web/README.md`、`docs/live-workbench-20261224.md`、
  `backend/README.md`。

## 2026-12-24 Demo/legacy 发行隔离（P0.2 follow-up）

- 范围：落实用户明确要求——demo/legacy fixture 仅 dev/test/演示用，发行版
  不得包含 Demo 数据、legacy workbench、测试 run。之前只有 UI 标注/非主入口，
  本轮完成 bundler/打包层强制排除 + dist 校验。
- 实现：
  - `web/src/main.release.js` + `web/src/release/ReleaseApp.vue`：独立 release
    入口，只渲染 `LiveWorkbench.vue`；任何非 `#/workbench` hash（`#/`、
    `#/step/*`、`#/backend` 等）统一 replaceState 到 `#/workbench`，不加载
    首页/legacy 视图/store/fixture。
  - `web/scripts/legacy-isolation.mjs`：只维护一份 forbidden 模块正则与
    fixture marker 清单；`web/scripts/verify-release-dist.mjs`：构建后扫描
    dist 的 html/js/css/json，任何 legacy marker/`src/...` 路径出现即 exit 1，
    并校验 index.html 不引用 `/src/main.js`。
  - `web/vite.config.js`：`mode === 'release'` 时 `enforce:'pre'` +
    `transformIndexHtml order:'pre'` 把入口替换为 `/src/main.release.js`，并在
    `generateBundle` 检查 Rollup 模块图，任何 legacy/demo 模块（App.vue、
    main.js、home/、steps/、store/workspace.js、data/{real,realTraces,demo,steps}.js、
    AppTopbar/WorkflowSidebar/.../sidebar/ 等）都会让构建失败。
  - `web/package.json`：新增 `build:release`（vite build --mode release &&
    node scripts/verify-release-dist.mjs）；`web/build.sh` / `web/build.ps1`
    仍产出 dev/demo `web-dist`，并额外产出 release `web-release-dist`。
  - `deploy/Dockerfile` 改用 `npm run build:release`；API 默认 `--data-dir`
    为空库、不 seed demo（未改动 seed 逻辑，本就不存在）。
  - `LiveWorkbench.vue` 移除 topbar 的 `Legacy demo` 链接（dev 构建仍可从首页
    次级链接或直接 `#/step/:id` 进入只读 demo）；`App.vue` 恢复原样不加 prop。
  - 新测试 `web/test/release-isolation.test.mjs`：guard 正反例、dist scan
    干净/含 marker/缺 index 等 4 个用例。
- 验证（本机 macOS build root）：
  - `bash web/build.sh`（含 `npm test`）：**26 tests pass**；dev bundle
    3,749 kB JS / 6.2 MB；release bundle 1,357 kB JS / 3.8 MB；release guard +
    `verify-release-dist: OK`；release dist 扫描 0 个 `P01092`/`CP26086`/
    `soybean-C12/13-leaf-1`/`isometatlas.workbench.real.v1`/`Legacy demo` 等
    marker。
  - 用最新 API 二进制 + fresh `api-release-data`（`GET /api/projects` →
    `{"projects":[]}`）+ `--web-dir web-release-dist` 在 `127.0.0.1:8081`
    起临时实例，Playwright（Chrome）：`/`、`#/step/network`、`#/backend`、
    `#/workbench` → hash 均为 `#/workbench`、title `Live Workbench · IsoMetAtlas`、
    `.live-workbench` 存在、无 `.home`/`.legacy-demo-banner`/`.demo-link`/
    `.app-frame`、API health OK、0 console/page error；点 brand `#/` 仍回
    `#/workbench`；390px `scrollWidth=clientWidth=390`、0 error。
  - dev `web-dist` 在 `:8080` 快速回归：`#/` 首页 `.home`、`#/step/network`
    legacy banner + title、`#/workbench` Live Workbench 无 demo-link，均 0 error。
  - QA 脚本/截图（build root，不在 Git）：`qa-tools/release-isolation-smoke.mjs`、
    `qa-tools/dev-isolation-regression.mjs`、
    `qa-tools/shots-redesign/release-workbench-{desktop,mobile}.png`。
    临时 8081 API 与 `api-release-data` 已停止/清理。
- 未实跑 / 残留：
  - `docker build` 未在本机执行（仅改 Dockerfile；PostgreSQL compose 的
    实际 build/up 仍待有网络环境验证）。
  - 桌面安装包（macOS dmg 等）尚未实现；未来打包必须用
    `web-release-dist` 或等价的 `npm run build:release` 产物。
  - 下一步：P1 Feature Evidence / QC depth（Feature Explorer 等，见下）。
- 文档：更新 `web/README.md`、`docs/live-workbench-20261224.md`、
  `docs/roadmap.md`、`deploy/README.md`、`NEWS.md`。

## 2026-12-24 P0.2 Live Workbench UI（统一 `#/workbench`）

- 范围：按修订路线完成 P0.2 前端主线：统一 Live Workbench（Sidebar + Main +
  Step Navigator + 审核门），把现有 live 组件接入 7 步；旧 `#/step/:id`
  降级为明确标注的只读 legacy demo；`#/backend`/`#/live`/`#/projects` 兼容
  重定向到 `#/workbench`。下一步 P1 Feature Evidence/QC depth。
- 新前端文件：
  - `web/src/workbench/LiveWorkbench.vue`：项目选择/新建、gated run 选择/新建、
    API 健康检查、7 步导航、步骤参数侧栏（features/association/isotope+mirror/
    network/annotation library+RT model+polarity）、运行/重试/停止/新 revision、
    审核栏（note + Approve & continue / Request revision）、状态/锁定/stale/
    failed/approved 提示、audit trace、轮询（步骤 running 时 1s）。
  - `web/src/workbench/WorkbenchDesignStep.vue`：样本上传/本地路径注册/删除/
    参考样本设置、样本表、gated analysis 列表、design lock 显示。
  - `web/src/workbench/WorkbenchQcStep.vue`：`GET /api/runs/{id}/qc` QC 卡 +
    样本表 + 检测率 ECharts bar + QC replicate / blank 指标 + limits。
  - `web/src/App.vue`：路由 `#/workbench` 主入口（`live`）、`#/step/*` 为
    `demo` 并加 Legacy precomputed demo banner；`HomeView.vue` 主 CTA 指向
    `#/workbench`，旧 demo 作为次级链接；`AppTopbar.vue` 旧工作台徽标明
    `Legacy demo · read only`，Live Workbench 链接指向 `#/workbench`。
- 工作台复用现有组件：Step2/4/5 `LiveRunResults.vue`，Step4
  `LiveEvidenceBrowser.vue`，Step6 `LiveNetworkView.vue`，Step7
  `LiveAnnotationView.vue` + `LiveLibraryReview.vue` + `LiveLibraryRelease.vue`；
  组件按 run/revision/attempt/state 设 key，在 gated 步骤完成时重新挂载取新产物。
- 后端改动（随本轮）：
  - `GET /api/runs/{id}/qc`（`qc_assessment.go` `GetQCAssessment` +
    `step_views_api.go`）：读 `qc/qc-summary.json`；未生成返回 200
    `available:false+reason`，未知 run 404；`workflow_api_test.go` 覆盖。
  - **修复 network 相对配置路径依赖 cwd**：`Config.ConfigsDir` + `--configs-dir`/
    `ISOMETATLAS_CONFIGS_DIR`；未显式指定时 `discoverConfigsDir` 从 cwd 和可执行
    文件父目录向上找 `configs/relations/adducts-negative.csv`；gated 与 legacy
    auto-run 的 feature-network 请求都使用解析后的绝对路径；
    `deploy/Dockerfile` 增加 `COPY configs /app/configs`；新测试
    `configs_dir_test.go`。真实 QA 发现并修复：API 从 `web/` cwd 启动时
    network 曾报 `opening adduct table configs/relations/... No such file`。
  - `/api/libraries` 新增 `spectra_count`/`compounds_count`（`library_review.go`）；
    筛选掉只有 header 的 spectra（`kegg-gmx-ms1-tidymass`），Workbench Step7
    默认选择有数据的 `mona-tidymass`。
  - `LiveEvidenceBrowser.vue` 修正：gated run 状态保持 `awaiting_review`，
    表清单现在在任何 jobs 列表变化时重载（不再只等 legacy run 终态）。
  - `selectRun` 恢复时聚焦 `workflow.current_step`（review_required/最后一步），
    不再每次强制回到 Design；QC blank 缺失字段按 0 显示。
- 真实浏览器 QA（Playwright/Chrome，native OpenMS 3.6.0 + MoNA 缓存库，demo 项目
  4 个真实 negative 样本）：创建 gated run `run-20261224-095607-597`，逐步 UI
  run/approve 全 7 步通过：features 4/4、62,287 consensus；QC replicate 明确
  not computable / blank 0.0%；association assignment 100 行/页 + parquet
  50 行/页；isotope 13,255 clean of 19,239、mirror 46 supported/136 ambiguous；
  network 35,130 edges/63 components/12,341 recurrent/46,416 recurrent features；
  annotation 454 supported/127 weak/252 rejected、1,186 pairs、TDC 292 target/23
  decoy、15,884 compound candidates/10,015 features、candidate 表 50 行/页；
  最终 succeeded、7 步 Approved、`All seven steps approved`；桌面 0 console/page
  error；390px `docScrollWidth=docClientWidth=390` 单列且 0 error；`#/backend`
  规范化到 `#/workbench`；legacy banner 正常。QA 后已删除该 run 及 jobs/logs/
  workflow 行（demo 当前 0 gated runs / 0 reviews / 0 releases）。
  截图：`~/Library/Caches/IsoMetAtlas-build/macos-arm64/qa-tools/shots-redesign/
  workbench-*.png`；脚本 `qa-tools/workbench-flow.mjs`、`workbench-finish.mjs`；
  QA 证据输出在 `qa-tools/workbench-flow.out`。
- 验证：`go test ./...`（新增 QC/configs 测试）、`go vet ./...`、web 22 tests +
  Vite build 通过；真实 UI 全流程 QA 通过。
- 文档：新增 `docs/live-workbench-20261224.md`；更新 roadmap/NEWS/web README/
  backend README。
- 运行状态：build root 为 `~/Library/Caches/IsoMetAtlas-build/macos-arm64`；
  最新 API binary 在 `127.0.0.1:8080`（cwd 可为 `web/`，configs 自动发现；
  `--openms-root ~/Library/Caches/IsoMetAtlas/openms-3.6.0 --library-dir
  ~/Library/Caches/IsoMetAtlas/libraries`）；Vite preview `127.0.0.1:4173`。
  启动命令（API）：
  `cd <repo>/web && nohup <buildroot>/bin/isometatlas-api --addr 127.0.0.1:8080
  --data-dir <buildroot>/api-data --openms-root ~/Library/Caches/IsoMetAtlas/openms-3.6.0
  --library-dir ~/Library/Caches/IsoMetAtlas/libraries --engine-bin
  <buildroot>/bin/imat-engine --web-dir <buildroot>/web-dist > <buildroot>/api-live.log 2>&1 &`。
- 已知限制 / 待办（下一步优先级）：
  1. ~~**Demo 发行隔离**~~ **已完成**（见上「2026-12-24 Demo/legacy 发行隔离」）：
     release 独立入口 + module guard + dist scan + `web-release-dist` +
     Dockerfile release build；残留 `docker build` 与桌面打包实跑。
  2. P1 Feature Evidence / QC depth：Feature Explorer（逐 feature 联合 consensus +
     pairing + assignment + network + annotation 证据，搜索/过滤/分页）、更深的
     QC/pairing 逐步视图、过滤预设参数化（当前 QC 只评估不删 feature）。
  3. P2：确定性 audit/review pack 导出、AI 摘要占位（仅在有确定性证据后）、
     桌面打包（macOS dmg + OpenMS bundle 许可/NOTICE）、PostgreSQL 部署 compose
     实际 build/up 验证（之前网络受限未构建）、auth/多租户、项目/run 删除 UI。
  4. P3：pathway/perf。
  5. 本机 Synology `.git/index` 再次 stale；本轮用 `GOFLAGS=-buildvcs=false`
     完成构建与提交，后续如 git 报 Stale NFS handle，可从 `.git/index N` 恢复
     或重新 `git read-tree HEAD`。
  6. 工作台参数表单覆盖常用参数；未暴露的高级参数仍可通过 API revision 传入。
     Step7 LiveLibraryRelease 已嵌入，但本轮 QA 仅验证空 releases 状态/渲染，
     新建 release 的交互建议在 P1 复核。

## 2026-12-24 P0.1 Gated workflow 后端（分步执行 + 审核门 + QC + 版本追溯）

- 范围：按修订路线先完成 P0.1 后端；P0.2 Live Workbench UI 尚未开始，现有
  `#/backend` 和 legacy demo 未改动。
- 7 个逻辑步骤（`workflow.go`）：
  1. `design` — 设计校验 + 确定性 `workflow/design-lock.json` 快照，只做审核；
  2. `features_consensus` — 顺序 `openms_featurefinder` → `openms_consensus`；
  3. `qc_assessment` — Go 实时 QC（`qc/qc-summary.json`，只评估不删 feature）；
  4. `ms2_association` — `associate_batch`；
  5. `isotope_mirror` — 每极性 `isotope_pairing` → `ms2_mirror`；
  6. `feature_network` — 每极性 `feature_network`；
  7. `annotation_release` — 每目标极性 `library_match`（复用现有候选/评审/发布 API）。
- 状态机：`not_started/running/review_required/approved/revision_required/failed/stale`；
  API 派生 `locked/locked_reason/allowed_actions`。Run 新增状态
  `awaiting_review/ready/revision_required/stale`，全部批准后 `succeeded`。
  后端强制前一步必须 approved；未批准步骤不能运行；`approve` 仅
  `review_required`；`request-revision` 仅 `review_required` 且需要 note；
  `retry` 仅 `failed`；旧 superseded run 拒绝再运行/再修改。
- 持久化：`store.go` migration 新增 `workflow_runs`、`workflow_steps`、
  `workflow_events`（SQLite/PostgreSQL 兼容）；`workflow_store.go` 增删查改；
  `store.DeleteLibraryReviews` 供 Step 7 重跑清旧评审。
- 参数/产物追溯：
  - `WorkflowStep` 存 effective `params`（含 map）、`params_hash`、
    `input_hash`（之前 approved steps 的 output_hash 合并 sha256）、
    `output_hash`（对 artifact 文件路径/大小/内容递归 SHA-256）、
    `job_ids/artifacts/attempt/revision`；
  - 重试/revision_required 重跑前只清理本步骤自己的输出目录（`withinRoot`
    校验，批准步骤永不清）；
  - `ReviseWorkflowStep` 新建子 revision run（新 RunDir、新 manifest；旧 run
    目标及下游 steps 置 `stale` + stale_reason，旧上游保持 approved；子 run
    的设计仅在 design-lock 字节一致且旧 design 已 approved 时继承批准，
    否则重新 `review_required`）；第一版不复制旧产物，子 run 从头逐步跑；
  - `workflow_events` 记录 run_created/step_review_required/step_started/
    step_succeeded/step_failed/step_approved/revision_requested/step_stale/
    revision_created/design_inherited/workflow_completed，含 actor/note/hashes；
  - API 启动 `recoverInterrupted` 将遗留 running 的 workflow step 置 failed
    并写事件。
- API（`workflow_api.go`, `server.go`）：
  - `POST /api/projects/{id}/runs` 当 `execution_mode:"gated"` 返回 201
    WorkflowView（不再启动 auto run）；普通请求行为不变；
  - `GET /api/runs/{id}/workflow`、`GET /api/runs/{id}/audit`；
  - `POST /api/runs/{id}/steps/{step}/run|retry|approve|request-revision`；
  - `POST /api/runs/{id}/revise`（body `step_key` + params/reviewer/note）。
- 参数形状（步骤 builder 从 step params 读取，不再吃全局 cfg 子 map）：
  - features：`workers/threads/image/feature_finder`（feature_finder 放
    buildFeatureFinder 期望的 req["params"] 中，修正了参数传递）；
  - association：`workers/association`；isotope_mirror：`isotope/mirror`；
    network：`network`；annotation：`spectra` 必填 + `compounds/rt_model/
    polarity` + library 选项。验证使用临时 id/RunDir 克隆，不因旧输出存在误报。
- QC（`qc_assessment.go`）：解析 `#CONSENSUS` header 的 `intensity_<idx>` 列 +
  `MAP` 行匹配 manifest 样本；每样本 detected/missing_fraction/median
  intensity；QC replicate 需 ≥2 QC（raw CV median、CV≤30% 比例、log1p Pearson
  中位相关），不足明确 `not_computable` + 原因；blank 描述性
  blank_signal_fraction 与 blank/non-blank median ratio；不做 feature 过滤。
- 测试：
  - `workflow_test.go`：`TestWorkflowHappyPathAndGates`（7 步全流程/门禁/
    hashes/audit/auto run 拒绝）、`TestWorkflowRevisionRequestFailureRetryAndStale`
    （revision request → attempt2 → runtime failure → retry → child revision v2
    + stale + design 继承）、`TestWorkflowRecoveryMarksRunningStepFailed`、
    `TestQCComputationMetrics`；
  - `api/workflow_api_test.go`：`TestWorkflowGatedRunAPI` 覆盖 HTTP create/
    workflow/audit/approve/run/request-revision/rerun/revise/stale/409/404；
  - `go test ./...`、`go vet ./...`、`go test -race ./internal/jobs ./internal/api`
    全部通过。
- 真实 native 快速验证：在 demo 项目 `proj-20261224-073707-fc1`（现有真实
  mzML + 真 OpenMS 3.6.0 + Rust + 缓存 MoNA/KEGG-gmx）创建 gated run
  `run-20261224-092539-560`，逐步 run/approve 7 步：features_consensus 8.1s、
  QC 0.5s、association 0.5s、isotope_mirror 1.0s、network 0.5s、annotation
  1.0s（总 11.8s）；62,287 consensus features；真实 QC 样本检测/缺失 +
  blank 指标（1 QC → replicate `not_computable`）；library match 833/9,718
  候选；annotation/network API 可读 gated run；最终 succeeded、22 audit events。
  测试后已删除该 smoke run 目录、jobs/logs、workflow 行，保持 demo 项目干净。
- 符号位置：`backend/internal/jobs/workflow.go`（状态/动作/视图）、
  `workflow_jobs.go`（参数/builders/执行/哈希）、`workflow_store.go`、
  `qc_assessment.go`、`backend/internal/api/workflow_api.go`、测试文件；
  文档 `docs/workflow-gated-20261224.md`，更新 roadmap/backend README/NEWS。
- 注意：Synology 又出现 `.git/index` Stale NFS handle；用同步生成的
  `.git/index 2`（与 7b9c846 一致）替换后恢复，已可正常 git status/build。
- 下一步：P0.2 Live Workbench UI（`#/workbench` Sidebar/Main/Step Navigator、
  workflow API 对接、现有 live 组件复用、legacy demo 降级）；之后 P1 Feature
  Evidence Explorer / QC 完善 / SSE 可选。

## 2026-12-24 M4 live annotation / network 完整步骤视图

- 后端新增：
  - `GET /api/runs/{id}/annotation?polarity=`（最新 succeeded library_match job
    的 summary、calibration、score_histogram、top_candidates、候选总数；
    无 job 返回 200 available:false）；
  - `GET /api/runs/{id}/annotation/candidate`：候选行 + review；spectrum 候选
    读取 canonical library spectrum 记录/峰、由 consensus MAP + work_root
    定位 mzML、按 assignment CSV 几何选 best-owner scans、调用
    `imat-engine ms2-spectrum` 抽真实观测峰，以与 Rust 相同的 sqrt 强度贪心
    cosine 选 best scan，返回 observed/library/matched peaks、cosine/matched；
    compound 只返回 MS1 候选与 review，不伪造 MS2；抽取失败以 warnings 呈现；
    sample 文件名做路径字符校验。
  - `GET /api/runs/{id}/network?polarity=&component_id=&edge_kind=&edge_status=&offset=&limit=`：
    summary、components（member_count 降序）、选中组件节点/有向边、kind/status
    计数、edge table（kind/status 过滤、50/页、core 优先、strong→candidate→
    unresolved→recurrent 排序）；未知组件 404、错误 offset/limit 400、缺
    artifacts 200 available:false。
- 前端：新增 `LiveAnnotationView.vue` 与 `LiveNetworkView.vue`，挂到
  `BackendView` 的 run detail（LiveRunResults 之后、LiveEvidenceBrowser 之前）：
  - annotation：5 统计卡；TDC calibration 曲线（全宽）、cosine 直方图、top
    candidates 条形图；spectrum/compound 候选表（status/decision 过滤、搜索、
    50/页、FDR q/TDC/RT/decision）；View 打开 evidence detail（字段网格 +
    library spectrum record + 真实 MS2 mirror 双向上/下 stick 图 + matched
    pairs 信息 + assigned scans 列表）；compound detail 不显示 mirror。
  - network：5 统计卡；edge kind / component edge type 2 图表；组件选择器 +
    ECharts circular 可点击节点 graph（representative 橙色、边按 kind 着色、
    无向去重、tooltip 显示 annotation/corr）；组件字段、可点击节点表与节点详情；
    edge table 过滤与翻页；移动端单列、无页面横向溢出。
- 真实 QA：
  - annotation：summary 454 supported / 127 weak / 252 rejected、315 features
    with candidates、1,186 tested pairs、TDC 292 target/23 decoy、compound
    9,718 / 6,556 features；3 charts。CITRATE feature 842（cosine 0.7733，
    15 matched peaks）详情打开真实 scan 3007，mirror cosine 0.7733 与候选一致；
    另 top 候选 feature 2240 cosine 0.9804829597 与 Rust 完全一致（16 pairs，
    scan 567）；compound 5-Hydroxy-L-tryptophan 详情正常无 mirror。
  - network：62,287 features / 35,130 edges（130 core/199 strong/170 candidate）
    / 63 components / 12,341 recurrent clusters；edge kinds adduct 268/isf 88/
    isotope 699/recurrent 34,075；默认 C000006（3 nodes/6 directed edges）graph
    + node 点击变化；切换 C000011 更新；adduct+strong 过滤 149 edges，翻页
    51–100；0 console/page error；390px `docScrollWidth=390`，表格在自身
    wrapper 内横向滚动（edge table 250/1407）。
- 测试：新增 `backend/internal/jobs/annotation_view_test.go`
  (sqrt cosine/pairs、library spectrum 解析、peaks/mzML resolve)；API pipeline
  test 增加 annotation summary/candidate(+400/404)、network(+filters/400/404)；
  `go test ./...`、`go vet ./...`、web 22 tests/build、browser QA 全部通过。
  文档：`docs/live-step-views-20261224.md`，更新 roadmap/backend README/
  web README/NEWS/HANDOFF；修正 docs/library-matching 校准阈值行数为 291。
- 当前 API `127.0.0.1:8080`（带 `--library-dir` 与最新 API）与 preview `4173`
  保持运行；demo 数据仍为 0 accepted / 0 releases，候选 pending；真实
  `library/neg` 为 schema 1.2 校准输出。
- M4 列表项 “live feature-network and annotation views with ECharts” 已完成；
  剩余非阻塞项：live pairing/QC 逐步详情视图（legacy 已有），以及此前列出的
  真实多 run 验证/批量审查、独立 benchmark、auth/多租户、桌面打包。

## 2026-12-24 M5 TDC FDR/RT 模型 + 多 run 合并 + 版本化建库发布

- Rust `engine/src/library.rs`：
  - Schema 1.2；candidate 列追加 `tdc_outcome, fdr_qvalue, rt_reference_seconds,
    rt_error_seconds, rt_tolerance_seconds, rt_status`（compound 行追加 RT 4 列）；
  - feature-level TDC：best target cosine 对 best shifted-fragment decoy cosine，
    tie 归 decoy（保守）；阈值降序 `estimated_fdr=(decoys+1)/max(targets,1)` cap 1，
    q-value 为 suffix min（`min_{threshold<=score} FDR`）；输出
    `library-fdr-calibration.csv`；summary 增加 `fdr` 计数与 `rt` 计数；
  - 新增 `--rt-model <tsv>`：读 `key_type,key,adduct,polarity,rt_model_seconds,
    rt_tolerance_seconds,...`；spectrum 按 spec id 后 fallback compound id；
    `rt_consistent` / `rt_outlier` / `no_rt_model`，不改变排序、不臆造惩罚；
  - 边界：TDC q 值是 shifted-fragment decoy 的经验估计（不是独立验证 FDR）；
    RT 是 observed-RT 一致性检查（不是 RT 预测/漂移校正）；Rust 63 tests 通过。
- Go/API：
  - `library_match` job 支持 `rt_model`，artifacts 增加
    `library-fdr-calibration.csv`；
  - 新增 `library_releases` 表（SQLite/PostgreSQL）与 `library_release_store.go`；
  - `library_release.go`：
    - `GET /api/library-releases/sources`（有 accepted 的 succeeded run）；
    - `POST /api/library-releases`（`run_ids` 空=全部有 accepted 的 run；版本
      缺省自动 `vN`，显式版本校验 `[A-Za-z0-9][A-Za-z0-9._-]{0,63}`、重复 409；
      `min_rt_model_observations` 默认 2）；同步合并 accepted 评审，
      输出 `<data-dir>/library-releases/<rel-id>/` 下 33 列
      `library-release-entries.tsv`、`rt-model.tsv`、`library-release.json`；
    - 合并键：spectrum=`polarity+library_spectrum_id`，
      compound=`polarity+compound_id+adduct`；聚合 n_runs/n_acceptances、
      run_ids、statuses、tdc_outcomes、rt_statuses、query RT/mz/cosine 中位数、
      cosine max、min fdr_qvalue、reviewers、`run_id/reviewer: note`、flags、
      licence；rejected/deferred 不进；缺 candidate 行保留并加
      `candidate_row_missing`；
    - RT 模型行：同一 entry 覆盖 `>= min_rt_model_observations` 个不同 run
      且有 observed RT 才输出；每 run 先取 RT 中位数，跨 run 中位数 + MAD，
      tolerance=`max(30, 3*1.4826*MAD)`；key_type=`library_spectrum_id` 或
      `compound_id`；
    - 发布不可变：新版本写新目录不改旧目录；manifest 含 source_runs、counts、
      merge_policy、file bytes/sha256、边界说明；保存失败清理新目录；
    - `GET /api/library-releases`、`GET /api/library-releases/{id}`、
      `GET .../{id}/download|rt-model|manifest` 附件下载；
  - 运行导出列追加 TDC/RT 6 列（现 39 列）。
- 前端：
  - `LiveLibraryReview.vue`：spectrum 表新增 FDR q（含 TDC tag）、RT model 列；
    compound 表新增 RT model 列；启动表单新增 RT model release 选择（仅列出
    `rt_model_entries>0` 的 release，选择后传 `rt_model` 路径）。
  - 新增 `LiveLibraryRelease.vue`（`BackendView` 页面级底部，与项目/run 并列）：
    source run checklist（含 accepted 数/极性）、发布表单（name/version/
    created_by/min RT observations）、release 卡片（版本、数据计数、SHA-256、
    Entries/RT-model/Manifest 下载、无 RT 模型说明）、刷新。
- 真实验证：
  - 用新 engine 重跑真实 run library_match（旧输出保留在
    `library/neg-v1-evidence`，新输出 `library/neg` schema 1.2）：
    833 candidates / 9,718 compound；TDC 292 target features / 23 decoy
    features，全部 target q=0.003425（1/292），全阈值 FDR=0.0822；292 行
    calibration。
  - 浏览器 QA（1440/390）：接受 2 条 -> 发布自动 v1 + 显式 qa-v2；v1 2 entries
    (1 MS2/1 MS1)，min RT obs=1 时生成 2 行 RT model（spectrum 52.81s /
    compound 103.59s / tol 30s）；entries 33 列；v1 entries 在 v2 后完全一致；
    下载 entries/rt-model/manifest 200；刷新后 2 个版本仍在；0 console/page
    error；390px `docScrollWidth=390`，release grid 单列。
  - 真实 RT 模型应用：用 QA release 的 `rt-model.tsv` 跑 engine
    `--rt-model`（真实 run 输入）：summary `rt_model_entries=2`，
    `evaluated_rows=3 / consistent=3 / outlier=0`，候选行 3 条
    `rt_consistent`（feature 82 spectrum、compound 候选 2 条），其余
    `no_rt_model`。
  - QA 后清理 demo DB 的 `library_reviews`、`library_releases` 和 data-dir
    下 QA release 目录；当前 demo 为 0 accepted / 0 releases，候选 pending；
    新 calibrated library 输出保留。API 已重启带 `--library-dir`，preview
    4173 继续运行。`engine cargo test` 63 通过；`go test ./...`、`go vet`、web
    22 tests/build 通过。
- 剩余：独立 benchmark 校准 FDR/RT（当前仅经验 TDC/observed-RT 模型）、
  bulk review UX、多项目验证；M4 live annotation/network 全视图；auth/多租户、
  桌面安装包。

## 2026-12-24 M5 谱库候选人工审查 + 可审计建库导出

- 后端：
  - Store 迁移新增 `library_reviews`（SQLite/PostgreSQL，`run_id, polarity,
    candidate_key` 唯一键 upsert；保存 decision/note/reviewer/time）；
  - `--library-dir` / `ISOMETATLAS_LIBRARY_DIR` + `GET /api/libraries` 扫描
    canonical 谱库/化合物库目录；
  - `GET /api/runs/{id}/library-candidates`（polarity/type/status/decision/q/
    offset/limit；返回 rows/total/decision_counts/status_counts）；
  - `GET /api/runs/{id}/curation`、`PUT /api/runs/{id}/curation`（accepted/
    rejected/deferred + note + reviewer，candidate_key 由服务端生成）；
  - `POST /api/runs/{id}/library-export` 导出该 run/polarity 所有 accepted
    评审到 `<run>/exports/library-export-<id>/`：`library-entries.tsv`（33 列）
    + `library-export.json`（schema、计数、columns、SHA-256、边界说明）；
    `GET /api/runs/{id}/library-export/{exportId}/download` 附件下载；
  - 无 accepted 时导出 400；review 对应候选缺失时仍导出并追加
    `candidate_row_missing` flag。
- 前端：新增 `web/src/backend/LiveLibraryReview.vue` 并挂在 `BackendView` 的
  `LiveEvidenceBrowser` 之后：
  - 库目录选择/手动路径启动 library match（仅无 job 时显示），job 轮询与
    failed/cancelled 重试；
  - spectrum/compound 候选页签、状态/决策过滤、搜索、50 条分页、Accept/
    Reject/Defer + 备注 + Reviewer，保存后本地更新计数并清除过期导出；
  - 可审计导出区（计数、Export 按钮、导出结果、manifest 路径、TSV 下载）。
- 验证：Go 单测新增 catalog/candidates/reviews/export 与 API 端到端断言；
  `go test ./...`、`go vet ./...` 通过；真实 native run
  `run-20261224-073708-e5e` + 缓存 MoNA/KEGG-gmx 库浏览器 QA：833 spectrum /
  9,718 compound 候选；接受 `2-DEOXY-D-GLUCOSE` 与 `5-Hydroxy-L-tryptophan`，
  过滤/导出/下载/刷新持久化均通过，0 console/page error；390px 无页面横向
  溢出。QA 产生的 2 条评审与导出目录已从演示 DB/run 清理，候选保持 pending。
- 当前运行：API `127.0.0.1:8080` 已带 `--library-dir
  ~/Library/Caches/IsoMetAtlas/libraries` 重启；preview `4173`、web dist 已重建。
- 剩余：校准 FDR/RT 模型、批量/多 run 建库合并与版本发布；M4 的 live
  annotation/network 完整步骤视图；auth/多租户与桌面打包。

## 2026-12-24 M5 谱库匹配 MVP（Rust `library-match` + Go job/API）

- 新增 `engine/src/library.rs` + CLI `imat-engine library-match`：
  - 读 canonical `library-spectra.tsv`（CSV/TSV 引号安全；跳过 predicted/in-silico
    默认、极性不符、<3 峰、无 precursor 且 adduct 不认识的记录并计数）；
  - precursor 解析：有 `precursor_mz` 直接用；否则 `exact_mass + adduct` 仅对常见
    1:1/2:1 adduct 计算（`[M+H]+/[M+Na]+/[M+NH4]+/[M-H]-/[M+FA-H]-/[M+Cl]-/...`），
    否则显式跳过、不猜；
  - 对 consensus features 按 C12 > QC > Other > C13 选观测样本，经 Rust assignments
    几何匹配到 MS2 scans，mzML 提取碎片峰；MS2 sqrt 强度贪心 cosine + matched
    fraction；precursor ppm 窗口；
  - 同时支持 `library-compounds.tsv` 的 MS1 精确质量 + adduct 候选（二进制检索）；
  - 输出 `library-candidates.csv`、`library-compounds-candidates.csv`、
    `library-match-summary.json`；状态 `ms2_supported/ms2_weak/ms2_rejected/no_ms2`，
    `decoy_cosine` 是 +2.501234 Da 确定性 decoy 控制，**不是校准 FDR**。
  - 工具参数：`--polarity`、`--precursor-tol-ppm`、`--fragment-tol-ppm`、`--min-cosine`、
    `--min-matched-fraction`、`--top-candidates`、`--top-compounds`、
    `--include-predicted`、`--include-no-ms2` 等；Rust 测试 59 个通过。
- Go：新增 job kind `library_match`（`buildLibraryMatchJob`）；`POST /api/jobs` 可创建；
  新增 `CreateRunLibraryMatch` + `POST /api/runs/{id}/library-match`，自动填入 run 的
  consensus TSV / assignments_dir / work_root，输出 `<run>/library/<polarity>/`；
  `RetryJob` 允许非 run-step 的 library job（重试时 out_dir 加 `-retry-*` 后缀）。
  Go `go test ./...` 通过。
- 真实库准备（缓存，不进 repo）：用 `scripts/tidymass_adapter.py` 从旧 handoff 导出
  `~/Library/Caches/IsoMetAtlas/libraries/mona-tidymass`（5,000 MoNA spectra，14 MB，
  1,987 条 negative 可用）与 `kegg-gmx-ms1-tidymass`（1,308 compounds，3,924 个
  negative compound ions）。
- 真实 native 4-run run 上通过 API 运行 library_match：约 2 s；62,287 features / 2,958
  有 MS2；1,186 tested pairs → 833 行候选（454 supported、127 weak、252 rejected），
  315 个 feature 有候选；compound-ion 候选 9,718 行 / 6,556 features。文档
  `docs/library-matching-20261224.md`。
- 未完成：校准 FDR、RT 模型、人工审查/接受工作流与建库导出、前端 library 结果浏览器。

## 2026-12-24 原生 OpenMS 3.6.0 环境与真实 native 全链路验证

- 用 micromamba 2.10.0（装在 build root `tools/micromamba/bin/micromamba`）跑
  `packaging/macos/build_openms_bundle.sh --trim-tools`，生成 osx-arm64 OpenMS 3.6.0
  运行时 bundle：**`~/Library/Caches/IsoMetAtlas/openms-3.6.0`**（287 MB；含
  FeatureFinderMetabo / FeatureLinkerUnlabeledKD / TextExporter / MapAlignerPoseClustering /
  FileConverter；`--help` 均通过）。
- 当前 API 已用 native 模式重启在 `127.0.0.1:8080`：
  `--openms-root "$HOME/Library/Caches/IsoMetAtlas/openms-3.6.0"`，
  data dir 在 build root 的 `api-data/`。
- 真实 4-run 文件（work/full-c18/mzml/neg 可读的 QC_02.mzML、soybean-C12-leaf-3.mzML、
  soybean-C13-leaf-2.mzML、BK_05.mzML）通过新 API 建立项目
  `Native OpenMS 4-run demo`，一键全流程 native 运行约 15 s 全部 succeeded：
  - featurefinder：4/4 成功（native，sample-time ~32 s）
  - consensus：FeatureLinkerUnlabeledKD + TextExporter → 62,287 consensus features
  - associate_batch：96,652 features / 31,054 MS2 scans；11,749 assigned（37.83%）、
    5,535 unique + 6,214 shared_best_owner、19,305 no_feature；并产出 8 个 assignment CSV
    + 8 个真实 Rust parquet（如 8,469 行 BK_05）
  - isotope_pairing：19,239 pair candidates / 13,255 clean pairs
  - ms2_mirror：1,106 pairs_with_ms2；46 supported / 136 supported_ambiguous / 647 rejected
  - feature_network：35,130 edges（recurrent 34,075 / isotope 699 / adduct 268 / ISF 88），
    63 components，63 dedup groups
- `/api/runs/{id}/results` 全部字段可用；真实 UI（`#/backend`）验证 6 统计卡 + 5 图 +
  assignment CSV/Parquet 浏览器（Parquet 8,469 行分页读取）0 errors。
- 注意：`work/full-c18/mzml/neg` 里部分文件（如 QC_01.mzML、soybean-C13-leaf-1.mzML）
  处于 Synology Stale NFS handle，读取会失败；本次用可读的 QC_02/C12-leaf-3/C13-leaf-2/BK_05。

## 2026-12-24 M4 前端接入实时后端（Live projects / `#/backend`）

- 新增 `web/src/backend/BackendView.vue` + 路由 `#/backend`（别名 `#/live`、`#/projects`）：
  项目列表/创建、项目 reference sample 选择、样本表、mzML multipart 上传、路径注册、
  删除、完整 run 参数表单、启动 run、run 历史、选中 run 的逐步状态/子 job ID、取消、
  失败重试（新 run）、job 日志查看器、证据表/产物列表；queued/running 时每 1.5s 轮询。
- `web/src/api.js` 补全 M3 项目/样本/上传/run/job 接口（FormData 不做 JSON content-type）；
  `web/vite.config.js` 同时配置 dev 与 preview 的 `/api` 代理到 `127.0.0.1:8080`。
- 导航入口：首页 home-links 加 “Live projects”，workbench topbar 加 “Live projects”链接；
  App.vue 路由新增 backend 分支及 title；未改动原有真实证据 workbench（仍为只读 legacy 导出）。
- QA：用真实 API binary + fake native OpenMS/engine fixture 在浏览器走通全流程（创建项目 →
  上传 3 个 + 注册 1 个样本 → 选 reference → Start full run → 全部 6 步成功 → 点最后一步 Log
  显示 log + 4 张表；0 console/page errors）；390px `scrollWidth == clientWidth` 无横向溢出；
  home-responsive / home-interact 回归通过；`bash web/build.sh` 通过（22/22 tests）。
- 当前本机 API 已用真实 binary 起在 `127.0.0.1:8080`（data dir 在 build root
  `api-data/`，实时 4173 preview 通过代理连接）；本机 Colima/Docker 未启动、无 native
  OpenMS root，所以真实 OpenMS 步骤需先启动 Docker/OpenMS 才能跑通。
- 追加：`GET /api/runs/{id}/results`（Go 聚合 featurefinder/consensus/associate/
  isotope/mirror/network 摘要 + CONSENSUS TSV 计数，缺失产物记 warnings）；
  `web/src/backend/LiveRunResults.vue` 在 run 详情下显示 6 个统计卡 + 5 张 ECharts
  （consensus、MS2 assignment outcomes、isotope chains/pairs、MS2 mirror、network
  edges by kind；ChartCard 支持全屏/重置），QA fixture 验证 5 图 6 卡无报错。
- 追加（第 3 项）：后端 `/tables`/`/table` 支持 `.parquet`（纯 Go `parquet-go` v0.25.0，字符串化/空值），
  分页/精确过滤与 CSV/TSV 同契约；新增 `LiveEvidenceBrowser.vue`：MS1–MS2 assignment
  viewer（按 `assignment_quality` 过滤、ambiguous/shared 行高亮、分页、CSV/Parquet 源切换）
  + 通用 Parquet 浏览器。QA fixture 真实 `.parquet` 表验证 6 行读取/过滤/移动端无溢出。
- 追加（第 4 项）：Store 支持 PostgreSQL（`--db-url` / `ISOMETATLAS_DATABASE_URL`，
  `pgx/v5/stdlib` `$n` 占位符重写；SQLite 默认不变）；新增
  `deploy/Dockerfile`（Node web build + Rust engine + Go API + Vue）、`deploy/entrypoint.sh`、
  `deploy/docker-compose.yml`（PostgreSQL 16 + API 卷/OpenMS native root 挂载）、
  `deploy/README.md`、根 `.dockerignore`。PostgreSQL store 用临时 Docker 容器
  `postgres:16-alpine` 跑了真实集成测试（项目/样本/job/run 读写 + upsert）通过。
- 未完成：auth/多租户、desktop installers。

## 2026-12-24 M3 Go API 编排补完（SQLite / 上传注册 / 完整 run / 重试恢复）

- 新增 SQLite 持久化（`modernc.org/sqlite` v1.39.1，纯 Go）：`<data-dir>/isometatlas.db`
  存 jobs / projects / samples / runs；替代原 `jobs.json`。
- 新增项目/样本 API：`GET/POST /api/projects`、`GET/PATCH /api/projects/{id}`、
  `GET/POST /api/projects/{id}/samples`（路径注册）、`POST .../samples/upload`
  （multipart 流式上传，最大 2 GiB，字段顺序无关）、`GET/DELETE .../samples/{sampleId}`。
  上传/注册统一复制到 `projects/<id>/mzml/<polarity>/<normalized_id>.mzML`，记录
  bytes + SHA-256，拒绝重复 sample_id / 重复 (polarity, normalized_id)、路径逃逸/符号
  链接逃逸和 blank 参考样本。
- 新增完整 run 编排：`POST /api/projects/{id}/runs` 校验配置并写不可变
  `projects/<id>/runs/<run-id>/dataset-manifest.json`，依次执行子 job：
  `openms_featurefinder → openms_consensus（FeatureLinkerUnlabeledKD + TextExporter，
  排除 blank）→ associate_batch → isotope_pairing → ms2_mirror → feature_network`
  （按极性拆分后续步骤）。子 job 带 `project_id/run_id/step`；`GET /api/runs/{id}`、
  `/api/runs/{id}/jobs`、`/api/jobs?run_id=` 可查。`reference_sample` 校验并记录在
  config/manifest；沿用已验证的 `scripts/openms_consensus.py` 基线，不做额外 RT alignment。
  新增独立 job kind `openms_consensus`（Docker/native，取消时清理命名容器）。
- 重试与恢复：`POST /api/jobs/{id}/retry`（失败/取消的独立 job，记录 `retry_of` +
  attempt）、`POST /api/runs/{id}/retry`（新 run ID + 新输出目录）；API 启动时把残留
  queued/running 的 job/run 标为 failed（"interrupted by API restart"）供重试。
- 验证：`go test ./...`、`go test -race ./...`、`go vet ./...` 通过；新增 SQLite 持久化、
  sample 生命周期、consensus builder/blank 排除、fake OpenMS/Rust 全链路 run、run/job
  重试、重启恢复、HTTP multipart 上传等测试；`bash backend/build.sh` 构建 API 二进制到
  `~/Library/Caches/IsoMetAtlas-build/macos-arm64/bin/isometatlas-api`。
- 未做/边界：PostgreSQL、auth/多租户、Parquet 浏览、Vue 上传/run 界面（M4）。
  `backend/README.md` 已同步 API/存储/流水线说明；`docs/m3-api-20261201.md` 追加完成记录。

## 2026-12-24 前端 UI 重设计（ui-ux-pro-max 设计系统）

- 安装上游 `nextlevelbuilder/ui-ux-pro-max-skill`（commit `96cb393`）到 OpenCode
  `~/.config/opencode/skills/ui-ux-pro-max`（此前只有 DSH 移植插件 v1.5.1，OpenCode 未安装）。
- 按 skill 的 `--design-system` 结果（`design-system/isometatlas/MASTER.md`）重做视觉系统：
  Data-Dense Dashboard / App Shell，冷调 slate 画布（`#f1f5f9`）、深海军蓝外壳
  （`#0b1730`）、蓝色主色（`#1e40af/#2563eb`）+ 琥珀高亮（`#d97706`），1px 边框、
  8–12px 小圆角；字体换为 Fira Sans（正文/标题）+ Fira Code（数据/等宽）。
  同位素语义沿用：蓝色 = ¹²C/light，琥珀 = ¹³C/heavy。
- `web/src/styles/tokens.css` 全量更新 tokens；`web/src/charts/theme.js` 同步 ECharts
  配色与字体；全站 33 个 `.vue/.css/.js` 的旧暖色/teal/orange 硬编码色值统一映射到新色板。
- `web/src/home/HomeView.vue` 样式整体重写：深蓝 hero + 实时证据卡、KPI ledger 卡片、
  4 列 workflow bento（network 卡跨 2 列）、深蓝 evidence quote、4 色顶边 scope 卡、
  干净的 close band；模板结构、真实数据、路由、QA class 与 reduced-motion 全部保留。
- `ChartCard` / `MetricStrip` / `DataTable` / `FigureViewer` / `EmptyState` 收紧圆角与阴影。
- 验证：`bash web/build.sh`（`npm ci` + 22/22 tests + vite build）通过；preview 已重启
  在 `http://127.0.0.1:4173/`；home-responsive（1440/1280/1024/768/390 无横向溢出、0 error）、
  home-interact、home-draft、home-final-smoke 等 QA 通过；7 步 × 1440 截图无报错。
- 注意：`docs/frontend-v1/` 旧截图与 `figures/`、根目录两页 PPT 仍是旧暖纸视觉，
  需要新视觉素材时用新 QA 截图重新生成。

## 2026-12-18 前端 v1 真实数据版完成（先读这一节）

### 这轮完成了什么

- 把 `web/` 从 29-run 模拟 demo 切到**真实 legacy IsoMetAtlas 4-run 负离子证据**：默认工作台
  7 步（Project setup → Peak picking → Data QC → Light–heavy pairing → Feature network →
  Metabolite annotation → Functional & pathway annotation）全部用真实数据，不再用任何模拟数字。
- 真实数据来源与限制全部记录在 `docs/frontend-real-data-contract.md`（末尾「Delivery notes」
  列出实际数字、偏差、trace 参数和 UI 边界）。**不要**把 legacy 4-run 子集说成 full-C18；
  不要补 ISNEG；不要把 putative annotation 说成 confirmed identity；不要声称 ClassyFire 已跑。
- Feature network 的 **mock EIC overlay + A/B MS1 relation overlay** 参考了旧
  `04_Dashboard/web/src/components/NetworkTracePanel.vue`（点节点/点 incident edge → 更新
  EIC/MS1，按节点颜色、m/z 虚线、中性丢失/加合箭头），用真实 mzML 重新抽取，并接入新 UI 的
  缩放/全屏/详情卡交互。旧 dashboard 未改动。
- DSH 插件 `dsh-ui-ux-pro-max` v1.5.1 已安装到 Desktop profile（`plugin_manager`
  install_bundle → applied；skill / design_* 工具可用）。插件本体在
  `~/Documents/deepseek-harness/plugins/dsh-ui-ux-pro-max`，不是本 repo 的运行依赖。
- **Homepage（2026-12-18 后续追加）**：`web/src/home/HomeView.vue` 为进入
  `#/` 的新首页（editorial landing：真实 P01092 证据 hero 卡 + 真实 EIC SVG
  sparkline、5 个真实数字 ladder、7 张状态感知的 workflow 卡、annotation 9/12
  的 evidence pull-quote、4 条 scope 边界、closing CTA）。`App.vue` 增加 hash 路由：
  `/`/`#/` = 首页，`#/step/:id` 仍是可直接打开的 workbench deep link；workbench
  topbar 加 home 图标，mobile brand 回到 `#/`；“Open workbench” 续接当前
  workspace step（localStorage）。新 draft 时后续步骤卡锁定；直接访问 locked
  step 回退到当前 step。首页仍全部读真实 `realData` / `realTraces`，没有
  新增模拟数字；样式继续使用暖纸/深墨/teal-orange tokens。
- **两页 16:9 PPT（2026-12-18 追加）**：根目录
  `IsoMetAtlas_two_slide_overview.pptx`（+ 同名 `.pdf` 预览，13.333×7.5 in）。
  Slide 1 = 1600×900（DPR2）homepage 全屏截图；Slide 2 = 论文式五联组图
  **a–e**：a Peak picking → b Light–heavy pairing → c Feature network（CL0007
  graph + real A/B MS1 E02666 + legend/focus/relation rail + mock EIC apex facts）
  → d Metabolite annotation（MS2 mirror）→ e Functional annotation（KEGG-gmx ORA
  bubble）。图来自真实 app charts（2× capture，裁掉 dataZoom slider）；版面脚本
  `docs/frontend-v1/ppt/build_two_slide_ppt.py`，截图预览
  `docs/frontend-v1/slide-1-homepage.png` / `slide-2-evidence-figure.png`，
  构建说明 `docs/frontend-v1/ppt/README.md`。LibreOffice 渲染逐页检查无 overflow /
  overlap；PPT 结构 2 slides、16:9、slide 1 全幅图。
- **Clean 3:2 图（2026-12-18 再追加，用户自己做 PPT）**：`figures/`
  - `IsoMetAtlas_homepage_3x2_title-space.png`（3600×2400，3:2；顶部 375px 留白
    标题带 + homepage 截图）
  - `IsoMetAtlas_results_figure_3x2_title-space.png`（2508×1672，3:2；a–e 五联
    干净组图，无 deck 标题/页码；顶部 ~15% 空白标题区；c 面板含 CL0007 graph +
    mock EIC overlay + A/B MS1 E02666，a/b/d/e 带 compact stat strip）
  - `IsoMetAtlas_homepage_16x9_raw.png`（3200×1800，纯 16:9 截图，无标题带）
  构建：`docs/frontend-v1/ppt/build_clean_figure.py`（3:2 源 slide → LibreOffice
  240 DPI render → PNG）；homepage clean 由 PIL 在截图上加同款纸背景标题带。
  预览/说明：`docs/frontend-v1/ppt/README.md`。不再要求用户使用 root 的两页 PPT，
  但旧 PPT/PDF 仍保留未删。

### 关键文件

| 文件 | 说明 |
| --- | --- |
| `web/src/data/real.js` | 2,221,958 B；pure ESM；`realProject`, `realData`；223/223 独立校验通过 |
| `web/src/data/realTraces.js` | 196,732 B；4 个真实 mzML 的 native-RT EIC/MS1/MS2；pyteomics 抽取 |
| `web/src/data/build-real-data.py` | 确定性数据构建（3.4 s，重复构建 byte-identical） |
| `web/src/data/build-traces/` | 真实 trace 抽取/校验脚本 + README + summary |
| `web/src/store/workspace.js` | 真实证据只读 store；new-project 逐步「加载」真实结果；无 dirty/stale |
| `web/src/data/steps.js` | 真实 7 步文案/摘要（project/peak/qc/pairing/network/annotation/pathway） |
| `web/src/steps/real/Real*View.vue` | 7 个真实结果页（Init/Peak/Qc/Pairing/Network/Annotation/Pathway） |
| `web/src/components/sidebar/RealStepConfig.vue` | 真实 Data input / Parameters 侧栏（只读参数+项目输入） |
| `web/src/App.vue`, `AppTopbar.vue`, `WorkflowSidebar.vue` | hash 路由（home ↔ workbench）+ shell 真实文案 + 真实 view 挂载 |
| `web/src/home/HomeView.vue` | 新首页（hero / ledger / workflow / evidence quote / scope / CTA） |
| `web/test/real-data.test.mjs` | 9 个真实数据 invariant 测试；连同旧测试 `npm test` 22/22 |
| `web/README.md` | 真实版使用/交互/数据来源/限制说明 |
| `docs/frontend-real-data-contract.md` | 数据契约 + 实际交付数字 + 偏差（新增 Delivery notes） |

旧模拟 `web/src/data/demo.js`、`web/src/steps/Step*View.vue`、旧 `sidebar/*Config.vue` 仍留在
源码树里作为第一版设计归档，但**未被 App import、不进 bundle**；`web/README.md` 已注明。

### 核心真实数字（最终，已由数据构建器核验）

- 样本 4：BK_05(Blank, 1), QC_01(QC, 2), soybean-C12-leaf-1(mock, 3), soybean-C13-leaf-1(label, 4)；
  每个约 60.8–61.0 MiB；4-run subset / 全 C18 manifest 29 runs（**ISNEG 在 full manifest，但不在
  本 export**）。单 QC → 不计算 QC–QC reproducibility / drift，UI 明示。
- Peak：34,551 features；Σnpeaks 52,041（legacy summary 52,124，Δ83 已记录）；4 个 CentWave
  tuning profiles，**baseline retained**，从不自动应用；473 features 在 4 run 都检出。
- QC：C12–QC r=0.688，C13–QC r=0.634，median pairwise r=0.441；blank/QC paired 1,107，median
  ratio 0.811，14.9% <0.05；blank detected 3,699；**无 pass/fail gate**。
- Pairing：7,404 pair rows = 2,561 uniform candidates + 4,843 network-only hypotheses；522
  annotated（64 MS2-level incl. 1 carbon conflict + 458 MS1-only）；1,046 with network support；
  focused **P01092**（daidzin，C21，light 461.1105 / heavy 482.1810，label p 0.9647）。
- Network：**13,903 nodes** = 5,155 clustered + 8,636 singletons + 112 candidate-only
  （legacy summary 13,791 的差异已记录）；4,561 edges = isotope 2,997 / adduct 825 / ISF 739，
  core 3,091 + context 1,470；2,105 clusters（2–13，largest 13）。Focus **CL0007**：8 nodes，
  11 intra edges，4 incident edges，context 节点 M503T312_NEG（ISF E03559）。
- Annotation：2,561 candidates / 522 accepted；64 MS2-level / 458 MS1-only；538 MS1 C-conflict /
  1,501 unannotated；median score 0.844；CP26086 daidzin 的 observed MS2（mock，scan 2628，
  RT 311.904 s，28 peaks，CE 40）vs 12-peak library mirror，±10 ppm 下匹配 9/12（**没有重算
  cosine，也不声称 identity confirmed**）；sources MassBank 154 / PlantCyc-gma 139 / KEGG-gmx 99 /
  HMDB 81 / MoNA 49；22-row table。
- Pathway（derived ORA）：522 accepted → **132 mapped / 85 unique KEGG IDs → 106 pathways tested**
  （3 条 QC-only 0 背景通路排除）→ background 1,308；hypergeometric + BH → **仅 1 条显著**：
  phenylpropanoid biosynthesis 10/36，FDR 0.00529；Isoquinoline alkaloid FDR 0.0505（ns）。
  Sankey 是 top 8 by FDR（并注明只有 1 条显著），不是「8 条显著」。ClassyFire 未运行；12 个
  KEGG BRITE functional categories（重叠计数，和 183≠85）已注明不是化学分类。
- Traces：native mzML RT；`scan start time` 单位是分钟 ×60（与 legacy raw.rds 对过）。EIC 是
  ±30 s 内全部 72 个 MS1 scan（0.83 s 间隔；无 interpolation；保留 0）。CP26086 mock EIC apex
  310.615 s / 105,162,552（比 feature RT 311.919 早 1.30 s，UI 脚注写明）。Pairing light/heavy
  apex 310.615 / 311.045 s；blank-heavy 是真实 72 个 0。Observed MS2 只有 28 peaks（真实谱）。

### 验证记录（2026-12-18，build root 副本）

- 构建根：`$HOME/Library/Caches/IsoMetAtlas-build/macos-arm64/web-src`（Synology 树不装
  node_modules，不在此构建）。`npm test` → **22/22 pass**；`npm run build` → OK（bundle ~3.5 MB，
  主要是真实 `real.js` 2.2 MB + ECharts）。
- 7 步 × 1440：全渲染，**0 console/page errors**；图表数 project 2 / peak 4 / qc 3 / pairing 4 /
  network 5 / annotation 3 / pathway 3 = **24**；表格 7 个，固定高度自定义滚动条；
  `expand-audit`：24/24 全屏打开、canvas 正常、Esc 关闭、焦点恢复、`#app inert` 与 body 锁恢复。
- 响应式 1440/1280/1024/768/390 × 7 步：文档 `scrollWidth == clientWidth`（无横向溢出）；
  390 drawer 打开→点 Data QC→关闭并导航正常；`#topbar-menu` 正常。
- 表格：peak/qc/pairing/network/annotation/pathway 及 project 的横向/纵向自定义滚动条按需
  出现并可拖拽（overflows 实际 drag 验证；project table 仅横向溢出，QC 4 行 1440 下刚好无
  溢出——track 仍可见，idle 状态）。native overlay bar 已隐藏。
- Network 交互：默认 CP26086 / E02666；点 member M462 → identity、EIC aria-label、MS1
  relation 全部更新为 M462 / E00027；点 E03559（ISF）→ 切到 CP26086，MS1 =
  `A M503T312_NEG → B M461T312_3_NEG`、`Acetyl · 42.011 Da`；直接点 ECharts graph node
  （M462/CP26086/M451）和 edge（E00027）均生效；无错误。
- Zoom：EIC 滚轮后图像改变、Reset axes 后视觉恢复（±抗锯齿像素 hash 不同但读数相同）；
  fullscreen EIC canvas 1378×747 可交互；所有 Cartesian charts 都用 `axisZoom({x,y})`。
- New project 全流程（fresh localStorage）：New project → empty → 加载 real 4-run reference →
  Validate → Continue/Load 重复 7 步 → 全部完成 → Export review pack JSON
  (`isometatlas-real-review-DRAFT-01-2026-12-18.json`) → reload 后状态/步骤保持；0 errors。
  导出含 real metrics（features 34,551 / accepted 522 / focusedPair P01092）与 provenance。
- `Export review` 顶栏按钮与 sidebar CTA 共用 `exportReviewPack`；CSV 下载/排序/列宽等在
  pipeline agent 的 QA 中也已覆盖（Peak/QC/Pairing）。
- **Homepage QA（追加）**：1440/1280/1024/768/390 全页：无 console/page errors、
  `scrollWidth == clientWidth`；hero H1 / 证据卡 / ledger / 7 step cards / quote /
  scope / close CTA 均正常。路由：`/` → `#/` 首页，title 正确；点 Feature network
  card → `#/step/network`；topbar home 图标/mobile brand → 回 `#/`；browser
  back/forward 在首页与 step 间正常；deep link `#/step/peak` + reload 保持；
  unknown hash 回首页；locked deep link 回退当前 step。`The workflow` / `The evidence`
  / `Scope` 平滑滚动落点距 sticky nav 88px。新 draft：cards 2–7 disabled、状态
  `Local draft · 0/7 loaded`、`Open workbench` → project empty state。reduced-motion：
  hero 动画 none、sparkline dashoffset 0（可见）；无模拟数字。构建后 4173 预览
  仍为最新。截图：`docs/frontend-v1/home-1440.png`、`home-1440-full.png`、`home-1024.png`、`home-390.png`；QA 截图在 build root `qa-tools/shots/home-*`。

### 预览 / 构建

```sh
BUILD_ROOT="$HOME/Library/Caches/IsoMetAtlas-build/macos-arm64"
rsync -a --exclude node_modules --exclude dist web/ "$BUILD_ROOT/web-src/"
cd "$BUILD_ROOT/web-src" && npm test && npm run build
# 本轮预览由 build root 的 vite dev（4173）提供；用户浏览器 http://127.0.0.1:4173/
# QA 脚本在 $BUILD_ROOT/qa-tools/（playwright-core 1.66.1；Chrome 路径）
# 若 dev job 挂了，起新的：npm run dev -- --host 127.0.0.1 --port 4173
```

### 仍未做 / 边界

- 浏览器不重算任何真实分析；step 只是加载存储的 legacy 证据（顶部/footer/README 都写明）。
  接真实后端 job（OpenMS/tidymass/Rust）是下一步；上传的本地文件只进 input inventory。
- 本 export 只有 4 个 neg run（1 QC，无 ISNEG）；full manifest 29 run、pos 数据、IS 定量、
  QC–QC 重复性、drift、ClassyFire chemical class 都不在 v1 范围。
- ORA 是文档化 derived analysis（132 mapped / 85 IDs / 106 tested / 1 significant），
  依赖 putative accepted annotations，不可当因果或通路活性结论。
- **不要**在未同步 build root 的情况下声称 4173 已更新；本轮最终版需把最新
  `web/src/steps/real/` 和 `web/src/data/` 再 rsync 一次后 build。

---

## 2026-12-06 办公室 Windows 接续 + 2026-12-10 Mac 收尾（历史，保留）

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
- 2026-12-10 谱库格式层：新增 MS2 canonical schema + HMDB/GNPS/MassBank/MoNA/MSP
  转换器（`scripts/spectral_library.py`），以及 MS1 compound schema +
  KNApSAcK/KEGG/PlantCyc 转换器（`scripts/compound_library.py`）；RIKEN
  ReSpect/PMM 走 MassBank/MSP `--source riken`。当时 50 Python tests pass；
  仅准备层，谱库搜索/注释未实现；见 `docs/spectral-library-schema.md` 和
  `docs/compound-library-schema.md`。
- 2026-12-10 tidymass 库适配层：新增 `scripts/export_tidymass_library.R` +
  `scripts/tidymass_adapter.py`，直接复用旧 tidymass `databaseClass` 对象
  （`massdbbuildin` HMDB/MassBank/MoNA、MetMiner KEGG gmx MS1/MS2）并写出
  canonical `library-spectra.tsv`/`library-compounds.tsv`。R 端用 `attr()`
  读取 S4 slot，不加载 metid namespace（避免 NFS 上包加载卡住）；KEGG gmx MS2
  的 `mz` 是中性质量、源加合物已丢失，25,426 条谱全部标
  `precursor_mz_type=missing`，不得把中性质量当前体。6 个新测试；全套
  **56 Python tests pass**。已在旧库上跑通：HMDB 64,720 谱→4,050 compounds、
  MassBank 89,826→17,943、MoNA 5,000→1,865、KEGG gmx MS2 25,426→628；
  canonical 校验无 invalid。见 `docs/tidymass-library-adapter.md`。
- 建议下一步：先给 `network-edges.csv` 增加 `core_reject_reason`；再把 MS2
  mirror 状态 join 到 107 条可比 legacy 边和 27 条 candidate 上，判断
  RT/correlation 阈值是否值得放宽；不要以复现 legacy 计数为目标。
- 谱库：下一步 Rust `library.rs` 读取 canonical TSV + precursor/adduct 索引；
  MS1 compound 表先做 join（InChIKey / formula+exact mass）或 exact-mass 搜索，
  再做 annotation scoring/FDR。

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
