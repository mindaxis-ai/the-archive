import React, { useEffect, useState } from 'react'
import {
  FolderKanban,
  Plus,
  Trash2,
  Check,
  X,
  Pencil,
  Link2,
  Search,
  ChevronRight,
  BookOpen,
} from 'lucide-react'

export type KnowledgeBase = {
  ID: number
  Name: string
  Description: string
  Created: string
  Updated: string
  DocCount: number
  ReadyCount: number
  BlockCount: number
}

export type KBDocSummary = {
  ID: number
  Name: string
  Kind: string
  Version: number
  KBIDs: number[]
  KBNames: string[]
  ParseStatus: string
  ChunkStatus: string
  EmbedStatus: string
  Count: number
  Ready: number
  Date: string
  LastError: string
}

const stageText: Record<string, string> = {
  ok: '成功',
  failed: '失败',
  running: '进行中',
  pending: '未开始',
}

function stagePill(label: string, st: string) {
  const key = st || 'pending'
  return (
    <span className={'stage stage-' + key}>
      {label}·{stageText[key] || key}
    </span>
  )
}

export function KBView({
  kbs,
  docs,
  embedEnabled,
  create,
  update,
  remove,
  setKBDocs,
  importToKB,
  openDoc,
  searchInKB,
}: {
  kbs: KnowledgeBase[]
  docs: KBDocSummary[]
  embedEnabled: boolean
  create: (name: string, desc: string) => Promise<void>
  update: (id: number, name: string, desc: string) => Promise<void>
  remove: (id: number) => Promise<void>
  setKBDocs: (kbID: number, docIDs: number[]) => Promise<void>
  importToKB: (kbID: number) => void
  openDoc: (docID: number, kbID: number) => void
  searchInKB: (kbID: number) => void
}) {
  const [selectedID, setSelectedID] = useState<number>(kbs[0]?.ID || 1)
  const [name, setName] = useState('')
  const [desc, setDesc] = useState('')
  const [editing, setEditing] = useState<number>(0)
  const [editName, setEditName] = useState('')
  const [editDesc, setEditDesc] = useState('')
  const [assigning, setAssigning] = useState(false)
  const [pickedDocs, setPickedDocs] = useState<number[]>([])
  const [filter, setFilter] = useState('')

  useEffect(() => {
    if (kbs.length && !kbs.some((k) => k.ID === selectedID)) {
      setSelectedID(kbs[0].ID)
    }
  }, [kbs, selectedID])

  const activeKB = kbs.find((k) => k.ID === selectedID) || kbs[0]
  const memberDocs = activeKB
    ? docs.filter((d) => (d.KBIDs || []).includes(activeKB.ID))
    : []

  const submitNew = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!name.trim()) return
    await create(name.trim(), desc.trim())
    setName('')
    setDesc('')
  }

  const openAssign = () => {
    if (!activeKB) return
    setFilter('')
    setPickedDocs(memberDocs.map((d) => d.ID))
    setAssigning(true)
  }

  const toggleDoc = (docID: number) => {
    setPickedDocs((prev) =>
      prev.includes(docID) ? prev.filter((x) => x !== docID) : [...prev, docID]
    )
  }

  const removeFromKB = async (docID: number) => {
    if (!activeKB) return
    const next = memberDocs.filter((d) => d.ID !== docID).map((d) => d.ID)
    await setKBDocs(activeKB.ID, next)
  }

  const filteredDocs = filter.trim()
    ? docs.filter((d) =>
        d.Name.toLowerCase().includes(filter.trim().toLowerCase())
      )
    : docs

  return (
    <div className="kb-page">
      <div className="kb-page-head">
        <div className="kb-page-title">
          <FolderKanban />
          <div>
            <h2>知识库</h2>
            <small>
              共 {kbs.length} 个知识库 · {docs.length} 份文档（单文档可关联多个知识库，共享唯一向量）
            </small>
          </div>
        </div>
        <form className="kb-create-inline" onSubmit={submitNew}>
          <input
            maxLength={60}
            placeholder="新建知识库名称，例如：天机"
            value={name}
            onChange={(e) => setName(e.target.value)}
          />
          <input
            maxLength={200}
            placeholder="简介（可选）"
            value={desc}
            onChange={(e) => setDesc(e.target.value)}
          />
          <button type="submit" className="primary" disabled={!name.trim()}>
            <Plus />
            新建知识库
          </button>
        </form>
      </div>

      <div className="panes split">
        <section className="results">
          <div className="sub">全部知识库（{kbs.length}）</div>
          {kbs.map((kb) => (
            <div
              key={kb.ID}
              className={'kb-card-wrap ' + (activeKB?.ID === kb.ID ? 'picked' : '')}
            >
              {editing === kb.ID ? (
                <div className="kb-edit-row kb-card-edit">
                  <input
                    maxLength={60}
                    value={editName}
                    onChange={(e) => setEditName(e.target.value)}
                  />
                  <input
                    maxLength={200}
                    placeholder="简介（可选）"
                    value={editDesc}
                    onChange={(e) => setEditDesc(e.target.value)}
                  />
                  <div className="kb-item-actions">
                    <button
                      type="button"
                      className="primary"
                      disabled={!editName.trim()}
                      onClick={async () => {
                        await update(kb.ID, editName.trim(), editDesc.trim())
                        setEditing(0)
                      }}
                    >
                      <Check />
                      保存
                    </button>
                    <button
                      type="button"
                      className="outline"
                      onClick={() => setEditing(0)}
                    >
                      取消
                    </button>
                  </div>
                </div>
              ) : (
                <button
                  type="button"
                  className="kb-card-btn"
                  onClick={() => {
                    setSelectedID(kb.ID)
                    setAssigning(false)
                  }}
                >
                  <div className="kb-item-info">
                    <strong>
                      {kb.Name}
                      {kb.ID === 1 && <span className="kb-default-tag">默认</span>}
                    </strong>
                    {kb.Description && <small>{kb.Description}</small>}
                    <small>
                      {kb.DocCount} 份文档（就绪 {kb.ReadyCount}） · {kb.BlockCount} 个片段
                    </small>
                  </div>
                  <ChevronRight />
                </button>
              )}
            </div>
          ))}
        </section>

        {activeKB && (
          <section className="reader">
            <div className="toolbar">
              <FolderKanban />
              <strong title={activeKB.Name}>
                {activeKB.Name}
                {activeKB.ID === 1 ? '（默认）' : ''}
              </strong>
              <button
                type="button"
                title="编辑知识库"
                onClick={() => {
                  setEditing(activeKB.ID)
                  setEditName(activeKB.Name)
                  setEditDesc(activeKB.Description)
                }}
              >
                <Pencil />
              </button>
              {activeKB.ID !== 1 && (
                <button
                  type="button"
                  title="删除知识库"
                  onClick={() => {
                    if (
                      confirm(
                        `删除知识库「${activeKB.Name}」？仅移除分组，文档本身与向量不会丢失。`
                      )
                    ) {
                      void remove(activeKB.ID)
                    }
                  }}
                >
                  <Trash2 />
                </button>
              )}
            </div>

            <div className="actions">
              <button type="button" onClick={() => importToKB(activeKB.ID)}>
                <Plus />
                导入文档到此库
              </button>
              <button
                type="button"
                onClick={() => (assigning ? setAssigning(false) : openAssign())}
              >
                <Link2 />
                {assigning ? '返回文档列表' : '关联已有文档'}
              </button>
              <button type="button" onClick={() => searchInKB(activeKB.ID)}>
                <Search />
                在此库检索
              </button>
            </div>

            <div className="paper kb-detail-body">
              {activeKB.Description && (
                <p className="kb-detail-desc">{activeKB.Description}</p>
              )}

              {assigning ? (
                <div className="kb-assign-panel kb-assign-inline">
                  <div className="kb-assign-head">
                    <input
                      placeholder="筛选文档名…"
                      value={filter}
                      onChange={(e) => setFilter(e.target.value)}
                    />
                    <button
                      type="button"
                      className="link"
                      onClick={() => setPickedDocs(docs.map((d) => d.ID))}
                    >
                      全选
                    </button>
                    <button
                      type="button"
                      className="link"
                      onClick={() => setPickedDocs([])}
                    >
                      清空
                    </button>
                  </div>
                  {filteredDocs.length === 0 ? (
                    <small>暂无可关联文档</small>
                  ) : (
                    <div className="kb-assign-list kb-assign-tall">
                      {filteredDocs.map((d) => (
                        <label key={d.ID} className="kb-assign-opt">
                          <input
                            type="checkbox"
                            checked={pickedDocs.includes(d.ID)}
                            onChange={() => toggleDoc(d.ID)}
                          />
                          <span>
                            <b>{d.Name}</b>
                            <small>
                              {(d.KBNames || []).length
                                ? '已属：' + d.KBNames.join(' / ')
                                : '未关联'}{' '}
                              · {d.Kind || 'DOC'} ·{' '}
                              {d.EmbedStatus === 'ok' ||
                              (d.Count > 0 && d.Ready === d.Count)
                                ? '已向量化（共享单份向量）'
                                : '未向量化'}
                            </small>
                          </span>
                        </label>
                      ))}
                    </div>
                  )}
                  <div className="kb-assign-foot">
                    <small>
                      已选 {pickedDocs.length} / {docs.length} 份文档
                    </small>
                    <div className="kb-item-actions">
                      <button
                        type="button"
                        className="outline"
                        onClick={() => setAssigning(false)}
                      >
                        取消
                      </button>
                      <button
                        type="button"
                        className="primary"
                        onClick={async () => {
                          await setKBDocs(activeKB.ID, pickedDocs)
                          setAssigning(false)
                        }}
                      >
                        <Check />
                        保存关联
                      </button>
                    </div>
                  </div>
                </div>
              ) : memberDocs.length === 0 ? (
                <div className="kb-empty-detail">
                  <p>当前知识库暂无文档。</p>
                  <div className="kb-item-actions">
                    <button
                      type="button"
                      className="primary"
                      onClick={() => importToKB(activeKB.ID)}
                    >
                      <Plus />
                      导入文档
                    </button>
                    <button
                      type="button"
                      className="outline"
                      onClick={openAssign}
                    >
                      <Link2 />
                      关联已有文档
                    </button>
                  </div>
                </div>
              ) : (
                <div className="kb-doc-rows">
                  {memberDocs.map((d) => {
                    const embedSt =
                      d.EmbedStatus === 'failed' || d.EmbedStatus === 'running'
                        ? d.EmbedStatus
                        : d.Count > 0 && d.Ready === d.Count && embedEnabled
                        ? 'ok'
                        : d.EmbedStatus
                    return (
                      <div key={d.ID} className="kb-doc-row">
                        <div className="kb-doc-main">
                          <strong>{d.Name}</strong>
                          <small>
                            {d.Kind || 'DOC'} ·{' '}
                            {d.Version > 0 ? 'V' + d.Version : '未生成版本'} ·{' '}
                            {d.Count} 个片段
                            {embedEnabled
                              ? ` · 向量 ${d.Ready}/${d.Count}`
                              : ` · ${d.Date.slice(0, 10)}`}
                          </small>
                          <div className="stages">
                            {stagePill('解析', d.ParseStatus)}
                            {stagePill('切块', d.ChunkStatus)}
                            {stagePill('向量', embedSt)}
                          </div>
                          {d.LastError && (
                            <small className="doc-err">{d.LastError}</small>
                          )}
                        </div>
                        <div className="kb-item-actions">
                          <button
                            type="button"
                            className="outline kb-assign-btn"
                            onClick={() => openDoc(d.ID, activeKB.ID)}
                          >
                            <BookOpen />
                            打开
                          </button>
                          <button
                            type="button"
                            title="从此知识库移出（不删除文档）"
                            onClick={() => void removeFromKB(d.ID)}
                          >
                            <X />
                          </button>
                        </div>
                      </div>
                    )
                  })}
                </div>
              )}
            </div>
          </section>
        )}
      </div>
    </div>
  )
}
