# The Archive

Consult local knowledge with visible sources and citations.

The Archive is a planned [MindAxis AI](https://github.com/mindaxis-ai) tool for asking questions about your own documents and opening the passages behind an answer.

## Status

Planning. This repository contains the project brief. There is no runnable application or search index yet.

## Proposed workflow

1. **Index a local collection.** Start with a folder of Markdown and plain-text notes. Keep file names and passage locations so the index can point back to the documents.
2. **Ask a question.** Retrieve relevant passages and show which ones support the answer. If the collection has too little evidence, surface that gap.
3. **Inspect a citation.** Open a quoted passage in context and see which document it came from. Reindex edited or removed files so results reflect the current collection.

The first milestone is a local question-and-answer demo over a small folder, with citations that resolve to the original files. Storage, retrieval and model choices will be evaluated against that workflow.

## Related projects

- [Alchemy Furnace](https://github.com/mindaxis-ai/alchemy-furnace) — compose, run, and observe reusable AI Skills.
- [The Apothecary](https://github.com/mindaxis-ai/the-apothecary) — prepare behaviour datasets, fine-tune local models, and verify what they learned.
