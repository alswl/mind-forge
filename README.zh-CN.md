# mind-forge

[English](README.md) · 简体中文

[![CI](https://github.com/alswl/mind-forge/actions/workflows/ci.yml/badge.svg)](https://github.com/alswl/mind-forge/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/alswl/mind-forge)](https://github.com/alswl/mind-forge/releases)

**本地优先、面向 AI Agent 的卡片式写作与个人知识管理 CLI。**

把资料和思考变成文章、报告与摘要。`mf` 用一个 **Mind** 组织同一主题的目标、研究过程和可编辑成果，内容保存在普通的 Markdown 与 YAML 文件中，方便编辑、版本管理和复用。

```mermaid
flowchart LR
  subgraph Mind["Mind · 一个主题，共享上下文"]
    direction TB
    Intent["Prompt · 目标与约束"] --> Reason["Thinking · 推理与决策"]
    Evidence["Sources 与 Assets · 资料与媒体"] --> Reason
    Reason --> Article["Output · 文章"]
    Reason --> Summary["Output · 摘要"]
  end
  Article --> Build["构建 · 去除私密内容"]
  Summary --> Build
  Build --> MD[Markdown]
  Build --> HTML[HTML]
  MD --> Publish[发布]
```

一个 Mind 可以从研究开始，逐步形成多个交付物。每个 Output 都是可编辑的源稿，可以使用单个文件或有序的 Markdown 块；构建得到的 Markdown 和 HTML 是派生产物。私密内容保留在源稿中，方便作者阅读和编辑。

## 核心理念

| 理念 | 含义 |
| --- | --- |
| **知识流动（Diffusion）** | 让资料和已有创作在多个成果之间复用，检索时保留来源。 |
| **文档即代码（Document as Code）** | 用 Git 评审 Markdown 与 YAML，检查结构，以确定性的构建生成交付物。 |
| **面向 AI 的 CLI（AI Native CLI）** | 用结构化 JSON、可预测的退出码和 dry-run 预览，让 Agent 组合命令。 |
| **本地优先（Local first）** | 创作内容与资料登记保存在自己的仓库文件中。 |

## 产品特点

| 能力 | 可以做什么 |
| --- | --- |
| **卡片式写作** | 用有序的 Markdown 块组织长文，也可以使用单文件；同一个 Mind 可以发展出文章、摘要等多个 Output。 |
| **私密创作，公开交付** | 将私密批注和内容块留在草稿中；构建时去除，作者仍可直接阅读。 |
| **构建与发布** | 生成 Markdown 或 HTML，在 HTML 中渲染 Mermaid，自定义页面模板，运行资源转换流水线；将构建后的 Markdown 发布到本地，或生成语雀发布提示词。 |
| **安全整理** | 预览布局转换、移动和重命名，维护支持的引用关系，恢复中断的操作；适用范围见[存储约束](docs/guide/manage-content.md)。 |
| **术语一致性** | 维护共享术语表，检查用词并应用纠正，默认保留引用和逐字内容。 |
| **Agent 辅助写作** | 在同一份 Output 上接续写作、读稿和修订，确认当前版本后按目标发布（源码版）。 |

## 安装

```bash
curl -fsSL https://raw.githubusercontent.com/alswl/mind-forge/master/hack/install.sh | sh
export PATH="${MF_INSTALL_DIR:-${XDG_BIN_HOME:-$HOME/.local/bin}}:$PATH"
```

预编译版本支持 macOS、Linux 的 x86_64 和 ARM64 平台，安装脚本会校验 SHA-256。用 `mf version --check` 检查更新。自 v0.8.0 起，官方预编译版可用 `mf upgrade` [原地升级](docs/guide/install.md#upgrade-an-official-installation)。指定版本与源码构建方法见[安装指南](docs/guide/install.md)。源码构建固定使用 Go `1.26.11`，在 checkout 中运行 `hack/install.sh`。组件单元测试与外部 CLI 验收的分工见[开发流程](docs/dev/build-workflow.md)。

## 快速上手

使用 v0.7.0 或更高版本创建一个 Mind 和两个可编辑的 Output，然后构建文章：

```bash
mkdir my-repo && cd my-repo
mf init
mf project new research --layout category
mf mind new brief -p research
mf output new brief design -p research
mf output new brief summary --file -p research
```

源稿与构建产物分别保存：

```text
projects/research/
├── outputs/brief/
│   ├── design/01-opening.md   # 可编辑的内容块
│   └── summary.md            # 可编辑的单文件
└── build/brief/              # 由 mf build 生成
    ├── design.md
    └── design.html
```

编辑 `design/01-opening.md`，按需添加更多带编号的内容块，然后构建：

```bash
mf build projects/research::brief::design
mf build projects/research::brief::design --format html
```

结果位于 `projects/research/build/brief/design.md` 和 `design.html`。也可以使用 `--layout bundle`，把每个 Mind 的文件集中到各自目录中。完整流程见 [Mind 与 Output 指南](docs/guide/minds-and-outputs.md)。

构建会去除私密内容。发布是独立操作，使用已有的 Markdown 构建产物。私密标记和发布目标配置见[构建与发布](docs/guide/build-and-publish.md)。

## 与 Agent 一起写作

完整流程需要源码构建。用 [`mf`](skills/mf/SKILL.md) 从一个想法开始，或继续已有稿件。按需用 `mf-plan` 查证和规划、`mf-write` 起草和修订、`mf-review` 读稿和讨论反馈。各技能沿用同一个完整 Output 标识，例如 `projects/research::brief::design`。换会话时，用 `mf output show ID --handoff --json` 读回私密接续记录。

用 `mf-publish` 记录作者对当前版本的确认。实际交付需要明确的目标和发布授权。命令与流程见[技能索引](skills/README.md)和[构建与发布指南](docs/guide/build-and-publish.md)。

## 文档

| 任务 | 指南 |
| --- | --- |
| 创建与整理内容 | [Mind 与 Output](docs/guide/minds-and-outputs.md) · [移动、重命名与恢复](docs/guide/manage-content.md) |
| 查找与复用知识 | [资料管理](docs/guide/sources.md) · [术语](docs/guide/terms.md) |
| 生成交付物 | [构建与发布](docs/guide/build-and-publish.md) · [HTML 与图表](docs/guide/build-html.md) |
| 构建独立 Markdown，或用 `mf serve --file notes.md --watch` 在本机预览 | [独立 Markdown](docs/guide/build-html.md#standalone-markdown-files) · [保存后刷新预览](docs/guide/build-html.md#local-html-preview)（源码版） |
| 用 `mf preview notes.md` 对比两次提交，或对比提交与工作区草稿 | [浏览器预览](docs/guide/markdown-preview.md)（源码版） |
| 导出离线报告和可复用 SVG | [报告指南](docs/guide/reports.md)（v0.7.0 支持报告，WOFF2 与 SVG 素材需源码版） |
| 导出离线演示 | [幻灯片](docs/guide/build-html.md#offline-slide-decks)（源码版） |
| 按元数据渲染受管图片 | [图片渲染](docs/guide/build-and-publish.md#render-images-from-article-metadata)（源码版） |
| 查询精确行为 | [CLI 参考](docs/manual/README.md) · [内容布局](docs/manual/content-layout.md) |
| 开发 mind-forge | [构建与测试](docs/dev/build-workflow.md) |

[全部文档](docs/README.md) · `mf <command> --help`。在 v0.8.0 源码版中，用 `mf --lang zh-CN --help` 查看[简体中文帮助](docs/guide/cli-language.md)，也可设置环境变量 `MF_LANG=zh-CN`。
