<div align="center">
  <img src="assets/the-archive-logo.png" alt="The Archive · 藏经阁 logo" width="220" />

  <h1>The Archive · 藏经阁</h1>

  <p>Ask questions about local documents and inspect the source passages.</p>

  <p><a href="README_zh.md">中文</a> · <a href="https://mindaxis-ai.pages.dev/the-archive/">Website</a> · <a href="https://github.com/mindaxis-ai/the-archive">GitHub</a></p>
</div>

---

## Why The Archive

When an AI answers a question about your documents, you need a way to check where the answer came from. A short quotation may omit a condition, or a passage may belong to an older version of the file. The Archive is designed to let you open the cited material and read it in context.

## What the project plans to do

- **Index a local collection.** Begin with a small folder of documents. Keep file names and passage locations so citations can lead back to the source.
- **Answer with visible evidence.** Retrieve relevant passages, attach citations and excerpts to the answer, and indicate when the collection offers too little evidence.
- **Open the original passage.** Let readers inspect the surrounding text and judge whether it supports the answer.

## Quickstart

- **Download release**: grab the latest macOS (Apple Silicon) bundle from [GitHub Releases](https://github.com/mindaxis-ai/the-archive/releases/latest).
- **Build from source**:

```sh
npm ci
./build.sh
open "build/bin/藏经阁.app"
```

For first-run steps, model setup (LM Studio / Aliyun Bailian), and Alchemy Furnace MCP pairing, see [Desktop preview · Setup and providers (中文)](docs/quickstart.zh.md).

## Architecture

```mermaid
flowchart TB
    subgraph UI["Desktop UI (Wails 2 · React 19 · TypeScript)"]
        Lib["Library & Reader (Knowledge Bases Tab · All/Grouped · 3-Stage Status)"]
        QA["Unified Search & Q&A (KB / Doc Scope)"]
        Cfg["Multi-Provider Models · Tokenless MCP · About & Updates"]
    end

    subgraph Core["Go Core (Wails Bindings)"]
        Parser["Fallback Parser (MinerU -> VLM -> Default) & Parent-Child Chunker"]
        Retriever["Hybrid Retrieval (BM25 + sqlite-vec KNN + RRF · Single Vector Copy)"]
        Answerer["Grounded Q&A & Citation Verifier (Parent Context)"]
        MCP["Read-Only MCP Bridge (127.0.0.1 · /mcp & /mcp/<id>)"]
        Updater["Auto-Updater (GitHub Releases + SHA256)"]
    end

    subgraph DB["Local Single-File Storage (library.sqlite)"]
        Docs["knowledge_bases · kb_docs · docs & parent/child blocks"]
        FTS["words (SQLite FTS5 BM25 on Child Chunks)"]
        Vec["vec0 (sqlite-vec Cosine KNN · 1 Copy per Doc)"]
    end

    subgraph Ext["Optional External Integrations (Off by Default)"]
        Models["Multi-Provider / Multi-Machine (Embed · LLM · VLM · Rerank · MinerU)"]
        Furnace["Alchemy Furnace (archive_list_kbs · archive_search · archive_read)"]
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

    Retriever -. "Opt-in" .-> Models
    Answerer -. "Opt-in" .-> Models
    MCP -. "Loopback (No Token)" .-> Furnace
    Updater -. "On Demand" .-> GH
```

## Project status

The desktop preview runs as a local Wails 2 app backed by a single SQLite database (`library.sqlite`) with **SQLite FTS5** full-text search and **sqlite-vec** embedded vector KNN indexing. It supports a dedicated Knowledge Base tab (many-to-many organization, all/grouped views), automatic parse fallback (**MinerU → VLM → default offline parser**), **parent-child chunking**, three-stage document pipeline status with single shared vector copies, multi-provider/multi-machine model routing, token-free local MCP sharing (`archive_list_kbs`, `archive_search`, `archive_read` with strict `kb_ids` scoping — see [MCP Spec (中文)](docs/mcp.zh.md)), and GitHub Releases auto-updates. External models and MCP sharing are off by default.

## Related projects

[Alchemy Furnace](https://github.com/mindaxis-ai/alchemy-furnace) configures and runs agent capabilities. [The Apothecary](https://github.com/mindaxis-ai/the-apothecary) prepares behaviour datasets and evaluates fine-tuning experiments.
