<p align="center"><img src="assets/branding/isometatlas-icon.png" width="180" alt="IsoMetAtlas 图标"></p>
<h1 align="center">IsoMetAtlas</h1>
<p align="center"><strong>面向同位素标记法代谢物建库的证据引擎</strong></p>
<p align="center"><a href="README.md">English</a> · 简体中文 · <a href="NEWS.md">版本记录</a> · <a href="BUILDING.md">构建说明</a> · <a href="HANDOFF.md">开发交接</a></p>

## 项目定位

IsoMetAtlas 的开发目标是**助攻同位素标记法建库**：将轻/重同位素（例如 ¹²C/¹³C）的特征关系与逐样本、逐扫描的 MS1–MS2 证据结合，支持可检查、可追溯的代谢物谱库整理。

当前已实现 LC-MS 处理与关联基础层。**轻/重配对、同位素证据驱动的建库整理和谱库导出仍待实现**，不能把已有 candidate association 当作已确认化合物身份。

## 版本与安装

`v0.1.0` 是源码开发预发布，没有桌面安装包。按 [BUILDING.md](BUILDING.md) 构建；版本历史见 [NEWS.md](NEWS.md)。

独立审查发现的正确性问题尚待修复，详见 [HANDOFF.md](HANDOFF.md) 和 [Claude 修复任务](claude-fix-prompt-20261201.md)。本次版本不代表科学方法验证通过。

## 当前功能

- OpenMS：逐样本 feature detection、RT alignment 试验和 consensus 导出。
- Rust：直接从 mzML precursor 元数据关联 OpenMS featureXML，无需 MGF；支持单样本、batch、charge 检查、候选排序及 CSV/Parquet。
- Go：任务创建、进程编排、JSON job store、取消、日志与产物列表。
- Vue：任务面板、状态轮询、日志、取消与产物路径展示。
- Python：内部处理试验、逐扫描覆盖率/几何比较；参数预设和内部 MCP 调参辅助。

仓库保留历史 59 样本 C18 内测报告，不包含原始数据和产物，本次发布没有重跑该数据集。

## 架构与边界

用户自行转换的 centroided DDA mzML → OpenMS featureXML → Rust MS1–MS2 association → CSV/Parquet；Go 编排进程并向 Vue 提供 API。未来在此基础上增加轻/重同位素证据与可审计建库。

OpenMS 和 Rust 均作为外部进程运行，无 R/tidymass 运行时依赖。RAW 转换由用户的合法转换工具完成。DIA、数据库存储、feature/spectrum viewer 尚未实现。仓库内 configs 含本机实验路径，使用前需修改。

## 后续重点

1. 修复独立审查问题并加入小型回归测试。
2. 实现以 ¹²C/¹³C 为起点的轻/重特征配对和显式容差。
3. 关联同位素关系与逐扫描 MS1–MS2 证据，保留歧义、参数和来源。
4. 实现谱库整理、证据浏览、可复现导出与适当参考验证。

开发交接、工具链与限制见 [HANDOFF.md](HANDOFF.md)；数据契约见 [docs/data-contracts.md](docs/data-contracts.md)。不宣称 compound identity、annotation accuracy 或 calibrated FDR 已完成。

## 许可

[Apache-2.0](LICENSE)。第三方工具遵循各自许可；不分发 vendor reader 或转换镜像，详见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。
