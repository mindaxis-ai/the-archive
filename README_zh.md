<div align="center">
  <img src="assets/the-archive-logo.png" alt="藏经阁 · The Archive logo" width="220" />

  <h1>藏经阁 · The Archive</h1>

  <p>向本地资料提问，点开引用核对原文。</p>

  <p><a href="README.md">English</a> · <a href="https://mindaxis-ai.pages.dev/the-archive/">官网</a> · <a href="https://github.com/mindaxis-ai/the-archive">GitHub</a></p>
</div>

---

[桌面体验版 · 启动与模型接入](docs/quickstart.zh.md)

## 为什么做藏经阁

AI 根据你的资料回答问题时，读者需要知道答案来自哪个文件、哪一段。引用一句话可能漏掉前提，也可能引用了旧版本。藏经阁希望把原文片段和出处放到回答旁边，让读者能顺手打开上下文核对。

## 计划做什么

- **为本地资料建立索引。** 从一小组文档起步，保留文件名和片段位置，让引用能定位到原文。
- **让回答附上证据。** 检索与问题相关的段落，在回答里列出引用和原文片段。资料不足时，明确说明依据不足。
- **打开引用所指的片段。** 读者可以阅读前后文，判断原文是否支持回答里的判断。

## 项目状态

桌面体验版已支持本地资料索引、检索与引用定位。支持带出处的知识问答与炼丹炉 MCP 只读接入，外部模型和共享默认关闭。

## 相关项目

[炼丹炉](https://github.com/mindaxis-ai/alchemy-furnace)负责配置和运行 AI 角色的能力。[百草堂](https://github.com/mindaxis-ai/the-apothecary)负责准备行为训练数据并评估微调结果。
