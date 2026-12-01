<p align="center"><img src="assets/branding/isometatlas-icon.png" width="180" alt="IsoMetAtlas 图标"></p>
<h1 align="center">IsoMetAtlas</h1>
<p align="center"><strong>面向同位素标记法代谢物建库的证据引擎</strong></p>
<p align="center"><a href="README.md">English</a> · 简体中文 · <a href="NEWS.md">版本记录</a> · <a href="BUILDING.md">构建说明</a> · <a href="HANDOFF.md">开发交接</a></p>

## 项目定位

IsoMetAtlas 助力**同位素标记法代谢物建库**：将轻/重同位素（例如 ¹²C/¹³C）的特征关系与逐样本、逐扫描的 MS1–MS2 证据结合，支持可检查、可追溯的代谢物谱库整理。

当前版本提供 LC-MS 处理与关联引擎：OpenMS 特征检测与对齐、Rust 逐扫描 MS1–MS2 关联、Go 任务编排和 Vue 任务面板。OpenMS 任务在开发时通过 Docker 运行，打包版使用内置的 macOS 原生 OpenMS 环境，详见 [BUILDING.md](BUILDING.md)。

## 版本与安装

`v0.1.0` 是首个源码版本，按 [BUILDING.md](BUILDING.md) 构建；版本历史见 [NEWS.md](NEWS.md)。

## 当前功能

- OpenMS：逐样本 feature detection、RT alignment 和 consensus 导出。
- Rust：从 mzML precursor 元数据关联 OpenMS featureXML；支持单样本、batch、charge 检查、候选排序及 CSV/Parquet。
- Go：任务创建、进程编排、JSON job store、取消、日志与产物列表。
- Vue：任务面板、状态轮询、日志、取消与产物路径展示。
- Rust：从 OpenMS consensus 表识别同位素链、生成 C12/C13 轻/重峰候选配对，并用 MS2 镜像做验证（原型）。
- Python：内部处理试验、逐扫描覆盖率/几何比较；参数预设和内部 MCP 调参辅助。

仓库包含 59 样本 C18 内测报告。

## 架构

用户自行转换的 centroided DDA mzML → OpenMS featureXML → Rust MS1–MS2 association → CSV/Parquet；Go 编排进程并向 Vue 提供 API。后续在此基础上增加轻/重同位素证据与可审计建库。

OpenMS 和 Rust 均作为外部进程运行。仓库内 configs 含本机实验路径，使用前需修改。

## 后续重点

1. 实现以 ¹²C/¹³C 为起点的轻/重特征配对和显式容差。
2. 关联同位素关系与逐扫描 MS1–MS2 证据，保留歧义、参数和来源。
3. 实现谱库整理、证据浏览、可复现导出与参考验证。

开发交接、工具链与使用说明见 [HANDOFF.md](HANDOFF.md)；数据契约见 [docs/data-contracts.md](docs/data-contracts.md)。

## 许可

[Apache-2.0](LICENSE)。第三方工具遵循各自许可，详见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。
