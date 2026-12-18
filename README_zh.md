<div align="center">
  <img src="assets/the-archive-logo.png" alt="藏经阁 · The Archive logo" width="220" />

  <h1>藏经阁 · The Archive</h1>

  <p>向本地资料提问，点开引用核对原文。</p>

  <p><a href="README.md">English</a> · <a href="https://mindaxis-ai.pages.dev/the-archive/">官网</a> · <a href="https://github.com/mindaxis-ai/the-archive">GitHub</a></p>
</div>

---

## 为什么做藏经阁

AI 根据你的资料回答问题时，读者需要知道答案来自哪个文件、哪一段。引用一句话可能漏掉前提，也可能引用了旧版本。藏经阁希望把原文片段和出处放到回答旁边，让读者能顺手打开上下文核对。

## 计划做什么

- **为本地资料建立索引。** 从一小组文档起步，保留文件名和片段位置，让引用能定位到原文。
- **让回答附上证据。** 检索与问题相关的段落，在回答里列出引用和原文片段。资料不足时，明确说明依据不足。
- **打开引用所指的片段。** 读者可以阅读前后文，判断原文是否支持回答里的判断。

## 快速开始

- **直接下载**：前往 [GitHub Releases](https://github.com/mindaxis-ai/the-archive/releases/latest) 下载最新的 macOS（Apple Silicon）压缩包，解压后拖入「应用程序」目录即可运行。
- **从源码构建**：

```sh
npm ci
./build.sh
open "build/bin/The Archive.app"
```

完整的首次运行引导、模型接入（LM Studio / 阿里云百炼）与炼丹炉 MCP 配对说明，请参阅 [桌面体验版 · 启动与模型接入](docs/quickstart.zh.md)。

## 系统架构

```mermaid
flowchart TB
    subgraph UI["桌面前端 (Wails 2 · React 19 · TypeScript)"]
        Lib["我的藏书与阅读器 (知识库 · 全部/分组 · 三阶段状态)"]
        QA["混合检索与带出处知识问答 (按知识库/文档)"]
        Cfg["模型连接 · 无令牌多知识库 MCP · 关于与更新"]
    end

    subgraph Core["Go 核心引擎 (Wails Bindings)"]
        Parser["文档解析与分段 (MD / TXT / PDF · 解析/切块状态)"]
        Retriever["混合检索 (BM25 + sqlite-vec KNN + RRF · 单份向量)"]
        Answerer["证据问答与逐字引文校验"]
        MCP["本机只读 MCP 服务 (127.0.0.1 · /mcp 与 /mcp/<id>)"]
        Updater["版本检查与自动更新 (GitHub Releases + SHA256)"]
    end

    subgraph DB["单文件本地存储 (library.sqlite)"]
        Docs["knowledge_bases · kb_docs · docs & blocks"]
        FTS["words (SQLite FTS5 全文检索)"]
        Vec["vec0 (sqlite-vec 嵌入式余弦向量 · 每文档单份)"]
    end

    subgraph Ext["可选外部连接 (默认关闭)"]
        Models["LM Studio / 阿里云百炼 (向量 · 重排 · 问答)"]
        Furnace["炼丹炉 (archive_search · archive_read)"]
        GH["GitHub Releases"]
    end

    Lib --> Parser
    QA --> Retriever
    QA --> Answerer
    Cfg --> MCP
    Cfg --> Updater

    Parser --> Docs
    Parser --> FTS
    Retriever --> FTS
    Retriever --> Vec
    Retriever --> Docs
    Answerer --> Retriever

    Retriever -. "手动授权" .-> Models
    Answerer -. "手动授权" .-> Models
    MCP -. "本机回环 (无需令牌)" .-> Furnace
    Updater -. "手动触发" .-> GH
```

## 项目状态

桌面体验版基于 Wails 2 与单文件本地数据库（`library.sqlite`），内置 **SQLite FTS5** 全文检索与 **sqlite-vec** 嵌入式向量检索，已支持单文档多知识库关联（文档「全部 / 分组」视图）、文档三阶段处理状态（解析 / 切块 / 向量化）与单份向量防重复建库、混合检索与引用定位、带出处的知识问答、无令牌本机多知识库 MCP 接入（支持保存多个独立 `/mcp/<id>` 端点），以及「关于」面板与 GitHub Releases 自动更新。外部模型与共享默认关闭。

## 相关项目

[炼丹炉](https://github.com/mindaxis-ai/alchemy-furnace)负责配置和运行 AI 角色的能力。[百草堂](https://github.com/mindaxis-ai/the-apothecary)负责准备行为训练数据并评估微调结果。
