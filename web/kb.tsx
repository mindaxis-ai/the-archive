import React, { useState } from 'react'
import { FolderKanban, Plus, Trash2, Check, X, Pencil, Link2 } from 'lucide-react'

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
  KBIDs: number[]
  KBNames: string[]
  ParseStatus: string
  ChunkStatus: string
  EmbedStatus: string
  Count: number
  Ready: number
}

export function KBDialog({
  kbs,
  docs,
  close,
  create,
  update,
  remove,
  setKBDocs,
}: {
  kbs: KnowledgeBase[]
  docs: KBDocSummary[]
  close: () => void
  create: (name: string, desc: string) => Promise<void>
  update: (id: number, name: string, desc: string) => Promise<void>
  remove: (id: number) => Promise<void>
  setKBDocs: (kbID: number, docIDs: number[]) => Promise<void>
}) {
  const [name, setName] = useState('')
  const [desc, setDesc] = useState('')
  const [editing, setEditing] = useState<number>(0)
  const [editName, setEditName] = useState('')
  const [editDesc, setEditDesc] = useState('')
  const [assigningKB, setAssigningKB] = useState<number>(0)
  const [pickedDocs, setPickedDocs] = useState<number[]>([])
  const [filter, setFilter] = useState('')

  const submitNew = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!name.trim()) return
    await create(name.trim(), desc.trim())
    setName('')
    setDesc('')
  }

  const openAssign = (kbID: number) => {
    setEditing(0)
    setAssigningKB(kbID)
    setFilter('')
    setPickedDocs(docs.filter((d) => (d.KBIDs || []).includes(kbID)).map((d) => d.ID))
  }

  const toggleDoc = (docID: number) => {
    setPickedDocs((prev) =>
      prev.includes(docID) ? prev.filter((x) => x !== docID) : [...prev, docID]
    )
  }

  const filteredDocs = filter.trim()
    ? docs.filter((d) => d.Name.toLowerCase().includes(filter.trim().toLowerCase()))
    : docs

  return (
    <div
      className="shade"
      onClick={(e) => {
        if (e.target === e.currentTarget) close()
      }}
    >
      <section className="dialog kb-dialog" role="dialog" aria-label="知识库管理">
        <div className="toolbar">
          <FolderKanban />
          <h2>知识库管理</h2>
          <button aria-label="关闭" onClick={close}>
            <X />
          </button>
        </div>

        <form className="kb-create" onSubmit={submitNew}>
          <input
            maxLength={60}
            placeholder="新建知识库名称，例如：产品规范"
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
            新建
          </button>
        </form>

        <ul className="kb-list">
          {kbs.map((kb) => (
            <li key={kb.ID} className="kb-item-wrap">
              <div className="kb-item">
                {editing === kb.ID ? (
                  <div className="kb-edit-row">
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
                      <button type="button" className="outline" onClick={() => setEditing(0)}>
                        取消
                      </button>
                    </div>
                  </div>
                ) : (
                  <>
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
                    <div className="kb-item-actions">
                      <button
                        type="button"
                        className="outline kb-assign-btn"
                        onClick={() => (assigningKB === kb.ID ? setAssigningKB(0) : openAssign(kb.ID))}
                      >
                        <Link2 />
                        管理文档
                      </button>
                      <button
                        type="button"
                        title="编辑"
                        onClick={() => {
                          setAssigningKB(0)
                          setEditing(kb.ID)
                          setEditName(kb.Name)
                          setEditDesc(kb.Description)
                        }}
                      >
                        <Pencil />
                      </button>
                      {kb.ID !== 1 && (
                        <button
                          type="button"
                          title="删除知识库"
                          onClick={() => {
                            if (confirm(`删除知识库「${kb.Name}」？其中的文档将自动移回「默认知识库」，不会丢失。`)) {
                              void remove(kb.ID)
                            }
                          }}
                        >
                          <Trash2 />
                        </button>
                      )}
                    </div>
                  </>
                )}
              </div>

              {assigningKB === kb.ID && (
                <div className="kb-assign-panel">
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
                    <button type="button" className="link" onClick={() => setPickedDocs([])}>
                      清空
                    </button>
                  </div>
                  {filteredDocs.length === 0 ? (
                    <small>暂无文档</small>
                  ) : (
                    <div className="kb-assign-list">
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
                              {(d.KBNames || []).length ? '已属：' + d.KBNames.join(' / ') : '未关联'} · {d.Kind || 'DOC'} · {d.EmbedStatus === 'ok' || (d.Count > 0 && d.Ready === d.Count) ? '已向量化（共享单份向量）' : '未向量化'}
                            </small>
                          </span>
                        </label>
                      ))}
                    </div>
                  )}
                  <div className="kb-assign-foot">
                    <small>勾选的文档关联到「{kb.Name}」（不影响在其他知识库的归属，共享单份向量）</small>
                    <div className="kb-item-actions">
                      <button type="button" className="outline" onClick={() => setAssigningKB(0)}>
                        取消
                      </button>
                      <button
                        type="button"
                        className="primary"
                        onClick={async () => {
                          await setKBDocs(kb.ID, pickedDocs)
                          setAssigningKB(0)
                        }}
                      >
                        <Check />
                        保存
                      </button>
                    </div>
                  </div>
                </div>
              )}
            </li>
          ))}
        </ul>
      </section>
    </div>
  )
}
