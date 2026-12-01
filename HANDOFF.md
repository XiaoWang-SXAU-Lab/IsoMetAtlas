# 开发交接 · 2026-12-01（接手状态）

## 当前状态

上一轮独立审查的 10 项问题已修复并验证，报告见
`docs/claude-fix-report-20261201.md`。

本轮新增：

- Go backend 原生 OpenMS 模式：`--openms-root`，打包版无需 Docker；
- `packaging/macos/build_openms_bundle.sh`：构建可重定位的 osx-arm64 OpenMS bundle；
- Rust `imat-engine isotope`：从 OpenMS consensus 表识别同位素链、生成 C12/C13 轻重候选配对；
- Rust `imat-engine ms2-mirror`：用 MS2 碎片镜像验证配对；
- `imat-engine ms2-spectrum`：导出单张 MS2 扫描峰表（报告/调试用）；
- C18 pre/post review 对照、同位素/Mirror 原型报告和 Quarto HTML 报告。

## 环境

- macOS 27 / arm64；Rust 1.99.1（Homebrew rustup，`/opt/homebrew/opt/rustup/bin` 已在 `~/.zshenv`）；
- Go 1.26.2；Node 25.9.0；Python 3.14.4；Quarto 1.8.26；
- Docker Desktop 4.40 可选，原生 OpenMS 模式不需要 Docker；
- 原生 OpenMS bundle：`/Volumes/HubDisk/DockerDesktopData/openms-script-test`；
- 数据：`/Volumes/HubDisk/IsoMetAtlas-Demo/C18 banjixing`，处理产物在 `work/full-c18`。

## 已验证

- `cargo test --locked`：29 tests pass；`cargo clippy --all-targets` clean；
- `go test ./...`、`go vet ./...`、`go test -race ./...`：通过；
- Python comparison tests：19 tests pass；`npm test`：3 pass；Vue build（macOS）通过；
- C18 pre-review vs post-review engine：59/59 CSV + Parquet 字节一致；
- 原生 OpenMS 59 样本：71.3 s；Rust association：7.3 s，结果与基线一致；
- 原生 OpenMS QC_01（Docker 停止）：成功，mode=native；
- isotope/Mirror：见下。

## Isotope / MS2 mirror 结果

详细报告：

- `docs/isotope-pairing-prototype-20261201.md`
- `docs/isotope-ms2-mirror-report.html`（Quarto）

C18 consensus（26 samples/polarity：9 C12、9 C13、7 QC、1 IS）：

| Metric | neg | pos |
|---|---:|---:|
| consensus features | 135,314 | 150,458 |
| isotope-chain features | 41,504 | 43,335 |
| monoisotopic chain starts | 93,810 | 107,123 |
| isotope children removed | 41,504 | 43,335 |
| clean pair rows | 5,114 | 5,173 |
| MS2-supplied clean pairs | 752 | 653 |
| MS2 `supported` | 33 | 26 |
| MS2 `supported_ambiguous` | 50 | 26 |
| MS2 `weak` | 167 | 117 |
| MS2 `rejected` | 502 | 484 |
| `no_ms2` | 4,362 | 4,520 |

Monoisotopic filter effect on 15 ppm / 3 s isotope-like pairs:

| Polarity | Before features | Before pairs | After features | After pairs |
|---|---:|---:|---:|---:|
| neg | 135,314 | 33,271 | 93,810 | 1,348 |
| pos | 150,458 | 33,466 | 107,123 | 1,650 |

候选层明显减少；但**分子式/搜库还没有用 monoisotopic 表重跑**，所以不能把
候选层的改善直接当成最终公式/搜库改善。

## 关键命令

```bash
cd engine && cargo test --locked && cargo clippy --all-targets
cd ../backend && go test ./... && go vet ./... && go test -race ./...
python3 -m unittest discover -s scripts/tests -p 'test_*.py'
cd ../web && npm ci && npm test && npm run build
```

原生 API：

```bash
backend/bin/isometatlas-api \
  --data-dir work/api-native \
  --engine-bin engine/target/release/imat-engine \
  --openms-root /Volumes/HubDisk/DockerDesktopData/openms-script-test \
  --web-dir web/dist
```

Isotope / Mirror：

```bash
engine/target/release/imat-engine isotope \
  --consensus work/full-c18/consensus/consensus-neg-002/neg.tsv \
  --out-dir work/full-c18/isotope-pairing/neg-003

engine/target/release/imat-engine ms2-mirror \
  --pairs work/full-c18/isotope-pairing/neg-003/light-heavy-pairs-clean.csv \
  --consensus work/full-c18/consensus/consensus-neg-002/neg.tsv \
  --assignments-dir work/full-c18/engine-batch-native-full-001/assignments \
  --work-root work/full-c18 \
  --out-dir work/full-c18/ms2-mirror-neg-004
```

Quarto：

```bash
python3 -I scripts/isotope_report_figures.py
quarto render docs/isotope-ms2-mirror-report.qmd --to html
```

## 产物位置

```text
work/full-c18/isotope-pairing/neg-003/   monoisotopic-features.csv + pairs
work/full-c18/isotope-pairing/pos-003/
work/full-c18/ms2-mirror-neg-004/
work/full-c18/ms2-mirror-pos-004/
```

## 未完成 / 风险

- 还没有把 monoisotopic 表接入分子式/搜库，也没有跑 MS-FINDER 对照；
- `supported_ambiguous` 需要 isotope envelope / 碳数一致性来解决；
- 大量 clean feature 没有 MS2，不能仅靠 Mirror 完成全量配对；
- 没有标准品/人工真值，当前结果只能叫候选/一致性；
- 原生 OpenMS 在 macOS arm64 已验证；Windows GNU 未重验；
- vendor RAW 转换在 Apple Silicon 的 Docker 模拟下会崩，需要 Windows/Intel 或原生转换器；
- `.app`/dmg 壳、签名/公证还没做；
- Docker 虚拟磁盘尚未迁到外挂硬盘。

## 建议接手顺序

1. 先读 `docs/isotope-pairing-prototype-20261201.md` 和 Quarto 报告；
2. 复现上面的 isotope / mirror 命令；
3. 用 `monoisotopic-features.csv` 重跑分子式/搜库（建议 MS-FINDER），做清洗前后对照；
4. 做 isotope envelope / 碳数一致性，消除 ambiguous；
5. 用标准品/人工 MS2 审阅建立真值，再评估 accuracy；
6. 最后做 `.app`/dmg 包装、签名和公证。
