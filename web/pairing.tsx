import React, { useState } from 'react'
import { X, Copy, Cable, Plus, Trash2 } from 'lucide-react'
import type { KnowledgeBase } from './kb'

export type Pair = {
  Endpoint: string
  KBIDs: number[]
  KBNames: string[]
}

export type MCPShare = {
  ID: number
  Name: string
  KBIDs: number[]
  KBNames: string[]
  Endpoint: string
}

export function PairDialog({
  kbs,
  info,
  shares,
  close,
  start,
  stop,
  saveShare,
  deleteShare,
  copy,
  initialKB,
}: {
  kbs: KnowledgeBase[]
  info: Pair | null
  shares: MCPShare[]
  close: () => void
  start: (kbIDs: number[]) => void
  stop: () => void
  saveShare: (name: string, kbIDs: number[]) => Promise<void>
  deleteShare: (id: number) => Promise<void>
  copy: (s: string) => void
  initialKB: number
}) {
  // 空数组表示「全部知识库（默认）」
  const [allKBs, setAllKBs] = useState<boolean>(initialKB <= 0)
  const [selected, setSelected] = useState<number[]>(initialKB > 0 ? [initialKB] : [])
  const [consent, accept] = useState(false)
  const [shareName, setShareName] = useState('')

  const toggle = (id: number) => {
    setAllKBs(false)
    setSelected((prev) =>
      prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id]
    )
    accept(false)
  }

  const effectiveKBIDs = allKBs ? [] : selected
  const canStart = consent && (allKBs || selected.length > 0)

  const handleSavePreset = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!shareName.trim()) return
    await saveShare(shareName.trim(), effectiveKBIDs)
    setShareName('')
  }

  return (
    <div
      className="shade"
      onClick={(e) => {
        if (e.target === e.currentTarget) close()
      }}
    >
      <section className="dialog pair" role="dialog" aria-label="炼丹炉连接">
        <div className="toolbar">
          <Cable />
          <h2>连接炼丹炉</h2>
          <button aria-label="关闭" onClick={close}>
            <X />
          </button>
        </div>

        {info?.Endpoint ? (
          <>
            <p>
              <b>已开启本机 MCP 服务</b>（127.0.0.1，无需令牌）
            </p>
            <div className="kb-chips">
              {(info.KBNames || []).map((name, i) => (
                <span key={i} className="kb-chip">
                  默认：{name}
                </span>
              ))}
            </div>
            <button className="outline" onClick={() => copy(info.Endpoint)}>
              <Copy />
              {info.Endpoint}
            </button>
            <button className="primary" onClick={stop}>
              撤销授权并关闭服务
            </button>
          </>
        ) : (
          <>
            <p>
              可直接共享<b>全部知识库（默认）</b>，或勾选一个/多个知识库开启本机只读共享（127.0.0.1，无需令牌）。
            </p>
            <div className="pair-kbs" role="group" aria-label="选择要共享的知识库">
              <label className="pair-kb-option">
                <input
                  type="checkbox"
                  checked={allKBs}
                  onChange={(e) => {
                    setAllKBs(e.target.checked)
                    if (e.target.checked) setSelected([])
                    accept(false)
                  }}
                />
                <span>
                  <b>全部知识库（默认）</b>
                  <small>自动包含当前所有知识库中已就绪的文档</small>
                </span>
              </label>
              {kbs.map((kb) => (
                <label key={kb.ID} className="pair-kb-option">
                  <input
                    type="checkbox"
                    checked={!allKBs && selected.includes(kb.ID)}
                    onChange={() => toggle(kb.ID)}
                  />
                  <span>
                    <b>{kb.Name}</b>
                    <small>
                      就绪 {kb.ReadyCount}/{kb.DocCount} 份文档 · {kb.BlockCount} 个片段
                    </small>
                  </span>
                </label>
              ))}
            </div>
            <label>
              <input
                type="checkbox"
                checked={consent}
                onChange={(e) => accept(e.target.checked)}
              />
              允许本机炼丹炉只读检索所选知识库中的文档。若道友调用云端模型，原文片段可能外发。
            </label>
            <button
              className="primary"
              disabled={!canStart}
              onClick={() => start(effectiveKBIDs)}
            >
              {allKBs
                ? '开启本机 MCP（全部知识库）'
                : selected.length > 0
                ? `开启本机 MCP（已选 ${selected.length} 个知识库）`
                : '请至少选择一个知识库'}
            </button>
          </>
        )}

        <h3>已保存的独立知识库共享方案</h3>
        <p>可把不同的知识库组合单独保存为独立 MCP 地址（复用同一本机端口），供炼丹炉里不同道人分别连接。</p>
        <form className="kb-create" onSubmit={handleSavePreset}>
          <input
            maxLength={60}
            placeholder="方案名称，例如：天机专用"
            value={shareName}
            onChange={(e) => setShareName(e.target.value)}
          />
          <button
            type="submit"
            className="outline"
            disabled={!shareName.trim() || (!allKBs && selected.length === 0)}
          >
            <Plus />
            保存当前勾选
          </button>
        </form>
        {shares.length > 0 && (
          <ul className="kb-list">
            {shares.map((s) => (
              <li key={s.ID} className="kb-item">
                <div className="kb-item-info">
                  <strong>{s.Name}</strong>
                  <small>{(s.KBNames || []).join(' · ')}</small>
                  {s.Endpoint ? (
                    <button
                      type="button"
                      className="link"
                      onClick={() => copy(s.Endpoint)}
                    >
                      <Copy />
                      {s.Endpoint}
                    </button>
                  ) : (
                    <small>开启本机 MCP 服务后自动生效</small>
                  )}
                </div>
                <button
                  type="button"
                  title="删除共享方案"
                  onClick={() => void deleteShare(s.ID)}
                >
                  <Trash2 />
                </button>
              </li>
            ))}
          </ul>
        )}

        <h3>在炼丹炉里完成配对</h3>
        <ol>
          <li>打开目标道友的 MCP 设置，填入本机服务地址（令牌留空即可），点击连接。</li>
          <li>勾选 archive_list_kbs、archive_search 和 archive_read 后保存。若使用技能，也要在技能中放行工具。</li>
          <li>进入单人会话，批准检索和回读。可用示例《教材送审指南》提问。</li>
        </ol>
        <button
          className="link"
          onClick={() =>
            copy(
              '用 archive_search 搜索“三审”，再用 archive_read 读取相邻两段。只根据原文说明需交哪些材料，附知识库、文档名、版本、段落和 evidence_id。'
            )
          }
        >
          复制示例提问 <Copy />
        </button>
      </section>
    </div>
  )
}
