import React, { useState } from 'react'
import { Check, X, Plus, Trash2, Cpu, RefreshCw } from 'lucide-react'

export type ModelKind = 'embedding' | 'llm' | 'vlm' | 'rerank'

export type ModelEntry = {
  id: string
  name?: string
  kind: ModelKind
  baseURL?: string
}

export type ModelProvider = {
  id: string
  name: string
  kind: 'lm' | 'ali' | 'openai'
  baseURL: string
  apiKey: string
  enabled: boolean
  models: ModelEntry[]
}

export type ModelRef = {
  providerID: string
  modelID: string
}

export type AppSettings = {
  providers: ModelProvider[]
  embed: ModelRef
  llm: ModelRef
  vlm: ModelRef
  rerank: ModelRef
  mineruEnabled: boolean
  mineruURL: string
  mineruToken: string
}

const emptyRef: ModelRef = { providerID: '', modelID: '' }

export const defaultSettings: AppSettings = {
  providers: [
    {
      id: 'lm-studio',
      name: 'LM Studio（本机）',
      kind: 'lm',
      baseURL: 'http://127.0.0.1:1234/v1',
      apiKey: '',
      enabled: true,
      models: [],
    },
    {
      id: 'bailian',
      name: '阿里云百炼',
      kind: 'ali',
      baseURL: 'https://dashscope.aliyuncs.com/compatible-mode/v1',
      apiKey: '',
      enabled: false,
      models: [
        { id: 'text-embedding-v4', kind: 'embedding' },
        { id: 'qwen-plus', kind: 'llm' },
        { id: 'qwen-vl-max', kind: 'vlm' },
        { id: 'qwen3-rerank', kind: 'rerank' },
      ],
    },
  ],
  embed: emptyRef,
  llm: emptyRef,
  vlm: emptyRef,
  rerank: emptyRef,
  mineruEnabled: false,
  mineruURL: '',
  mineruToken: '',
}

const KIND_LABELS: Record<ModelKind, string> = {
  embedding: 'Embedding',
  llm: 'LLM',
  vlm: 'VLM',
  rerank: 'Rerank',
}

const TEMPLATES: Array<{ label: string; provider: Omit<ModelProvider, 'id'> }> = [
  {
    label: 'LM Studio',
    provider: {
      name: 'LM Studio（本机）',
      kind: 'lm',
      baseURL: 'http://127.0.0.1:1234/v1',
      apiKey: '',
      enabled: true,
      models: [],
    },
  },
  {
    label: 'Ollama',
    provider: {
      name: 'Ollama（本机）',
      kind: 'openai',
      baseURL: 'http://127.0.0.1:11434/v1',
      apiKey: '',
      enabled: true,
      models: [],
    },
  },
  {
    label: '阿里云百炼',
    provider: {
      name: '阿里云百炼',
      kind: 'ali',
      baseURL: 'https://dashscope.aliyuncs.com/compatible-mode/v1',
      apiKey: '',
      enabled: true,
      models: [
        { id: 'text-embedding-v4', kind: 'embedding' },
        { id: 'qwen-plus', kind: 'llm' },
        { id: 'qwen-vl-max', kind: 'vlm' },
        { id: 'qwen3-rerank', kind: 'rerank' },
      ],
    },
  },
  {
    label: 'DeepSeek',
    provider: {
      name: 'DeepSeek',
      kind: 'openai',
      baseURL: 'https://api.deepseek.com/v1',
      apiKey: '',
      enabled: true,
      models: [{ id: 'deepseek-chat', kind: 'llm' }],
    },
  },
  {
    label: '自定义 OpenAI 兼容',
    provider: {
      name: '自定义供应商',
      kind: 'openai',
      baseURL: 'https://api.openai.com/v1',
      apiKey: '',
      enabled: true,
      models: [],
    },
  },
]

function encodeRef(r: ModelRef): string {
  return r.providerID && r.modelID ? `${r.providerID}::${r.modelID}` : ''
}

function decodeRef(val: string): ModelRef {
  if (!val || !val.includes('::')) return emptyRef
  const [providerID, ...rest] = val.split('::')
  return { providerID, modelID: rest.join('::') }
}

export function ModelsDialog({
  initial,
  close,
  save,
  fetchModels,
  testEmbed,
}: {
  initial: AppSettings
  close: () => void
  save: (s: AppSettings) => Promise<void>
  fetchModels: (base: string, key: string) => Promise<string[]>
  testEmbed: (s: AppSettings) => Promise<void>
}) {
  const [s, setS] = useState<AppSettings>(initial)
  const [expanded, setExpanded] = useState<string>(initial.providers[0]?.id || '')
  const [draftModel, setDraftModel] = useState<Record<string, { id: string; kind: ModelKind; baseURL: string }>>({})
  const [fetched, setFetched] = useState<Record<string, string[]>>({})

  const updateProvider = (pid: string, patch: Partial<ModelProvider>) => {
    setS((prev) => ({
      ...prev,
      providers: prev.providers.map((p) => (p.id === pid ? { ...p, ...patch } : p)),
    }))
  }

  const addProvider = (tpl: Omit<ModelProvider, 'id'>) => {
    const id = 'p-' + Date.now().toString(36)
    setS((prev) => ({
      ...prev,
      providers: [...prev.providers, { ...tpl, id, models: [...tpl.models] }],
    }))
    setExpanded(id)
  }

  const removeProvider = (pid: string) => {
    setS((prev) => ({
      ...prev,
      providers: prev.providers.filter((p) => p.id !== pid),
      embed: prev.embed.providerID === pid ? emptyRef : prev.embed,
      llm: prev.llm.providerID === pid ? emptyRef : prev.llm,
      vlm: prev.vlm.providerID === pid ? emptyRef : prev.vlm,
      rerank: prev.rerank.providerID === pid ? emptyRef : prev.rerank,
    }))
  }

  const addModelTo = (pid: string) => {
    const d = draftModel[pid] || { id: '', kind: 'llm' as ModelKind, baseURL: '' }
    const mid = d.id.trim()
    if (!mid) return
    const overrideURL = d.baseURL.trim()
    setS((prev) => ({
      ...prev,
      providers: prev.providers.map((p) => {
        if (p.id !== pid) return p
        if (p.models.some((m) => m.id === mid && m.kind === d.kind)) return p
        return {
          ...p,
          models: [...p.models, { id: mid, kind: d.kind, ...(overrideURL ? { baseURL: overrideURL } : {}) }],
        }
      }),
    }))
    setDraftModel((prev) => ({ ...prev, [pid]: { id: '', kind: d.kind, baseURL: '' } }))
  }

  const removeModelFrom = (pid: string, idx: number) => {
    setS((prev) => ({
      ...prev,
      providers: prev.providers.map((p) =>
        p.id === pid ? { ...p, models: p.models.filter((_, i) => i !== idx) } : p
      ),
    }))
  }

  const optionsByKinds = (kinds: ModelKind[]) => {
    const out: Array<{ value: string; label: string }> = []
    for (const p of s.providers) {
      if (!p.enabled) continue
      for (const m of p.models) {
        if (kinds.includes(m.kind)) {
          out.push({
            value: encodeRef({ providerID: p.id, modelID: m.id }),
            label: `${p.name} / ${m.id}（${KIND_LABELS[m.kind]}）`,
          })
        }
      }
    }
    return out
  }

  const embedOpts = optionsByKinds(['embedding'])
  const llmOpts = optionsByKinds(['llm'])
  const vlmOpts = optionsByKinds(['vlm'])
  const rerankOpts = optionsByKinds(['rerank', 'llm'])

  return (
    <div
      className="shade"
      onClick={(e) => {
        if (e.target === e.currentTarget) close()
      }}
    >
      <section className="dialog models-dialog" role="dialog" aria-label="模型连接与供应商管理">
        <div className="toolbar">
          <Cpu />
          <h2>模型连接</h2>
          <button aria-label="关闭" onClick={close}>
            <X />
          </button>
        </div>

        <p className="models-lead">
          先在下方按<strong>供应商</strong>配置地址/密钥并添加模型（区分 Embedding / LLM / VLM / Rerank），再在上方按需为各处理环节指定模型；未指定时自动降级。
        </p>

        {/* 上半区：按任务分配模型 */}
        <div className="model-card">
          <div className="model-card-head">
            <strong>一、默认处理分配（跨供应商按需选用）</strong>
          </div>

          <div className="route-grid">
            <label>
              <span>
                <b>Embedding 向量模型</b>
                <small>入库子块向量化 + sqlite-vec 语义检索（每文档仅建一次）</small>
              </span>
              <div className="route-row">
                <select
                  value={encodeRef(s.embed)}
                  onChange={(e) => setS({ ...s, embed: decodeRef(e.target.value) })}
                >
                  <option value="">不使用（离线 BM25 + 字符混合检索）</option>
                  {embedOpts.map((o) => (
                    <option key={o.value} value={o.value}>
                      {o.label}
                    </option>
                  ))}
                </select>
                {s.embed.modelID && (
                  <button type="button" className="outline kb-assign-btn" onClick={() => void testEmbed(s)}>
                    测试
                  </button>
                )}
              </div>
            </label>

            <label>
              <span>
                <b>VLM 视觉模型（解析次选）</b>
                <small>提取图片文字/图表描述，并将扫描件与复杂表格转为 HTML</small>
              </span>
              <select
                value={encodeRef(s.vlm)}
                onChange={(e) => setS({ ...s, vlm: decodeRef(e.target.value) })}
              >
                <option value="">不使用（降级默认离线解析）</option>
                {vlmOpts.map((o) => (
                  <option key={o.value} value={o.value}>
                    {o.label}
                  </option>
                ))}
              </select>
            </label>

            <label>
              <span>
                <b>LLM 大语言模型</b>
                <small>根据命中的父块完整上下文生成带逐字引用的问答结论</small>
              </span>
              <select
                value={encodeRef(s.llm)}
                onChange={(e) => setS({ ...s, llm: decodeRef(e.target.value) })}
              >
                <option value="">不使用（降级为原文摘录）</option>
                {llmOpts.map((o) => (
                  <option key={o.value} value={o.value}>
                    {o.label}
                  </option>
                ))}
              </select>
            </label>

            <label>
              <span>
                <b>Rerank 重排模型（可选）</b>
                <small>对初筛 Top 12 候选片段精排，未配置时按 RRF 融合排序</small>
              </span>
              <select
                value={encodeRef(s.rerank)}
                onChange={(e) => setS({ ...s, rerank: decodeRef(e.target.value) })}
              >
                <option value="">不使用</option>
                {rerankOpts.map((o) => (
                  <option key={o.value} value={o.value}>
                    {o.label}
                  </option>
                ))}
              </select>
            </label>
          </div>

          <div className="mineru-box">
            <div className="fallback-chain">
              <span className={s.mineruEnabled && s.mineruURL ? 'chain-on' : ''}>① MinerU（解析首选）</span>
              <span>→</span>
              <span className={s.vlm.modelID ? 'chain-on' : ''}>② VLM 视觉模型</span>
              <span>→</span>
              <span className="chain-on">③ 默认离线解析</span>
            </div>
            <label className="check-row">
              <input
                type="checkbox"
                checked={s.mineruEnabled}
                onChange={(e) => setS({ ...s, mineruEnabled: e.target.checked })}
              />
              <span>启用 MinerU 解析服务（推荐用于复杂 PDF、公式与表格转 HTML）</span>
            </label>
            {s.mineruEnabled && (
              <div className="sub-fields">
                <input
                  placeholder="MinerU 地址，如 http://127.0.0.1:8000/file_parse"
                  value={s.mineruURL}
                  onChange={(e) => setS({ ...s, mineruURL: e.target.value })}
                />
                <input
                  type="password"
                  placeholder="Bearer Token（可选）"
                  value={s.mineruToken}
                  onChange={(e) => setS({ ...s, mineruToken: e.target.value })}
                />
              </div>
            )}
          </div>
        </div>

        {/* 下半区：按供应商管理 */}
        <div className="model-card">
          <div className="model-card-head">
            <strong>二、模型供应商（凭证一次配置，多模型复用）</strong>
          </div>
          <div className="tpl-bar">
            {TEMPLATES.map((t) => (
              <button
                key={t.label}
                type="button"
                className="outline kb-assign-btn"
                onClick={() => addProvider(t.provider)}
              >
                <Plus />
                {t.label}
              </button>
            ))}
          </div>

          <div className="provider-list">
            {s.providers.map((prov) => {
              const isOpen = expanded === prov.id
              const dm = draftModel[prov.id] || { id: '', kind: 'llm' as ModelKind, baseURL: '' }
              const listID = 'dl-' + prov.id
              return (
                <div key={prov.id} className={'provider-item ' + (prov.enabled ? '' : 'provider-off')}>
                  <div className="provider-head">
                    <label className="provider-toggle">
                      <input
                        type="checkbox"
                        checked={prov.enabled}
                        onChange={(e) => updateProvider(prov.id, { enabled: e.target.checked })}
                      />
                    </label>
                    <button
                      type="button"
                      className="provider-title"
                      onClick={() => setExpanded(isOpen ? '' : prov.id)}
                    >
                      <strong>{prov.name || '未命名供应商'}</strong>
                      <small>
                        {prov.models.length} 个模型 · {prov.baseURL || '未填地址'}
                      </small>
                    </button>
                    <button
                      type="button"
                      title="删除供应商"
                      onClick={() => removeProvider(prov.id)}
                    >
                      <Trash2 />
                    </button>
                  </div>

                  {isOpen && (
                    <div className="provider-body">
                      <div className="provider-fields">
                        <label>
                          供应商名称
                          <input
                            value={prov.name}
                            onChange={(e) => updateProvider(prov.id, { name: e.target.value })}
                          />
                        </label>
                        <label>
                          Base URL（OpenAI 兼容，含 /v1）
                          <input
                            value={prov.baseURL}
                            onChange={(e) => updateProvider(prov.id, { baseURL: e.target.value })}
                          />
                        </label>
                        <label>
                          API Key（本机免认证可留空）
                          <input
                            type="password"
                            autoComplete="off"
                            value={prov.apiKey}
                            onChange={(e) => updateProvider(prov.id, { apiKey: e.target.value })}
                          />
                        </label>
                      </div>

                      <button
                        type="button"
                        className="link"
                        onClick={async () => {
                          const ids = await fetchModels(
                            prov.baseURL.trim().replace(/\/+$/, ''),
                            prov.apiKey.trim()
                          )
                          setFetched((prev) => ({ ...prev, [prov.id]: ids }))
                        }}
                      >
                        <RefreshCw />
                        从接口读取可用模型列表
                      </button>
                      <datalist id={listID}>
                        {(fetched[prov.id] || []).map((id) => (
                          <option key={id}>{id}</option>
                        ))}
                      </datalist>

                      <div className="provider-models">
                        {prov.models.length === 0 ? (
                          <small>暂无模型，在下方添加模型 ID 并指定类型（Embedding / LLM / VLM / Rerank）</small>
                        ) : (
                          prov.models.map((m, idx) => (
                            <div key={idx} className="provider-model-row">
                              <span className={'stage stage-kind-' + m.kind}>{KIND_LABELS[m.kind]}</span>
                              <span className="mono">{m.id}</span>
                              {m.baseURL && <small className="mono">{m.baseURL}</small>}
                              <button
                                type="button"
                                title="移除模型"
                                onClick={() => removeModelFrom(prov.id, idx)}
                              >
                                <X />
                              </button>
                            </div>
                          ))
                        )}
                      </div>

                      <div className="add-model-row">
                        <input
                          list={listID}
                          placeholder="输入或选择模型 ID"
                          value={dm.id}
                          onChange={(e) =>
                            setDraftModel((prev) => ({
                              ...prev,
                              [prov.id]: { ...dm, id: e.target.value },
                            }))
                          }
                        />
                        <select
                          value={dm.kind}
                          onChange={(e) =>
                            setDraftModel((prev) => ({
                              ...prev,
                              [prov.id]: { ...dm, kind: e.target.value as ModelKind },
                            }))
                          }
                        >
                          <option value="embedding">Embedding（向量）</option>
                          <option value="llm">LLM（问答）</option>
                          <option value="vlm">VLM（视觉/表格）</option>
                          <option value="rerank">Rerank（重排）</option>
                        </select>
                        <button
                          type="button"
                          className="outline kb-assign-btn"
                          disabled={!dm.id.trim()}
                          onClick={() => addModelTo(prov.id)}
                        >
                          <Plus />
                          添加
                        </button>
                      </div>
                      <input
                        className="model-override-input"
                        placeholder="独立机器 Base URL（可选，留空继承上方供应商地址，如 http://192.168.1.21:1234/v1）"
                        value={dm.baseURL}
                        onChange={(e) =>
                          setDraftModel((prev) => ({
                            ...prev,
                            [prov.id]: { ...dm, baseURL: e.target.value },
                          }))
                        }
                      />
                    </div>
                  )}
                </div>
              )
            })}
          </div>
        </div>

        <button type="button" className="primary models-save" onClick={() => void save(s)}>
          <Check />
          保存配置
        </button>
      </section>
    </div>
  )
}
