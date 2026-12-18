import React, { useEffect, useState } from 'react'
import { AlertCircle, CheckCircle2, Download, ExternalLink, RefreshCw, X } from 'lucide-react'

export type VersionInfo = {
  version: string
  commit: string
  buildDate: string
}

export type UpdateCheckResult = {
  enabled: boolean
  has_update: boolean
  latest_version: string
  current_version: string
  notes: string
  page_url: string
  asset_name: string
  asset_size: number
}

const WEBSITE_URL = 'https://mindaxis-ai.pages.dev/the-archive/'
const REPO_URL = 'https://github.com/mindaxis-ai/the-archive'
const RELEASES_URL = 'https://github.com/mindaxis-ai/the-archive/releases'
const AUTHOR = 'yusanwen-code'
const AUTHOR_URL = 'https://github.com/yusanwen-code'

const TECH_LIST = [
  'Wails 2',
  'Go 1.25 · SQLite FTS5 · sqlite-vec',
  'MCP Go SDK',
  'React 19 · TypeScript · Vite',
]

const LINKS = [
  { label: '官方网站', url: WEBSITE_URL, detail: 'mindaxis-ai.pages.dev' },
  { label: '作者', url: AUTHOR_URL, detail: AUTHOR },
  { label: 'GitHub 仓库', url: REPO_URL, detail: REPO_URL.replace('https://github.com/', '') },
]

function fmtSize(n: number) {
  if (n < 1024) return `${n} B`
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`
  return `${(n / 1024 / 1024).toFixed(1)} MB`
}

export function AboutDialog({
  close,
  getVersion,
  openUrl,
  checkUpdate,
  applyUpdate,
  getUpdateProgress,
  notify,
}: {
  close: () => void
  getVersion: () => Promise<VersionInfo>
  openUrl: (url: string) => Promise<void>
  checkUpdate: () => Promise<UpdateCheckResult>
  applyUpdate: () => Promise<string>
  getUpdateProgress: () => Promise<number>
  notify: (msg: string) => void
}) {
  const [version, setVersion] = useState<VersionInfo | null>(null)
  const [showUpdate, setShowUpdate] = useState(false)

  useEffect(() => {
    let cancelled = false
    getVersion()
      .then((v) => {
        if (!cancelled) setVersion(v)
      })
      .catch(() => {
        if (!cancelled) setVersion(null)
      })
    return () => {
      cancelled = true
    }
  }, [])

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape' && !showUpdate) close()
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [close, showUpdate])

  const handleOpen = (url: string) => {
    openUrl(url).catch((e) => notify('无法打开外部链接：' + String(e)))
  }

  return (
    <>
      <div
        className="shade"
        onClick={(e) => {
          if (e.target === e.currentTarget) close()
        }}
      >
        <section className="dialog about" role="dialog" aria-labelledby="about-title">
          <div className="toolbar">
            <h2 id="about-title">关于</h2>
            <button aria-label="关闭" onClick={close}>
              <X />
            </button>
          </div>

          <div className="about-card">
            <div className="about-head">
              <img src="./logo.png" alt="藏经阁" />
              <div className="about-meta">
                <h3>藏经阁 · The Archive</h3>
                {version && <span className="mono">版本 {version.version}</span>}
              </div>
            </div>

            <div className="about-intro">
              <p>
                向本地资料提问，点开引用核对原文。本地索引与离线混合检索，可选模型问答与炼丹炉 MCP 只读接入。
              </p>
              <button
                type="button"
                className="outline"
                onClick={() => setShowUpdate(true)}
              >
                <Download />
                检查更新
              </button>
            </div>

            <ul className="about-links">
              {LINKS.map(({ label, url, detail }) => (
                <li key={url}>
                  <a
                    href={url}
                    target="_blank"
                    rel="noopener noreferrer"
                    onClick={(e) => {
                      e.preventDefault()
                      handleOpen(url)
                    }}
                  >
                    <span className="about-link-label">{label}</span>
                    <span className="about-link-detail mono">{detail}</span>
                    <ExternalLink aria-hidden="true" />
                  </a>
                </li>
              ))}
            </ul>
          </div>

          <details className="about-tech">
            <summary>构建信息与技术栈</summary>
            {version && (
              <dl>
                <dt>提交</dt>
                <dd className="mono">{version.commit || '–'}</dd>
                <dt>构建日期</dt>
                <dd className="mono">{version.buildDate || '–'}</dd>
              </dl>
            )}
            <h4>技术栈</h4>
            <ul>
              {TECH_LIST.map((tech) => (
                <li key={tech}>{tech}</li>
              ))}
            </ul>
          </details>
        </section>
      </div>

      {showUpdate && (
        <UpdateDialog
          close={() => setShowUpdate(false)}
          openUrl={openUrl}
          checkUpdate={checkUpdate}
          applyUpdate={applyUpdate}
          getUpdateProgress={getUpdateProgress}
        />
      )}
    </>
  )
}

type UpdatePhase =
  | 'checking'
  | 'available'
  | 'downloading'
  | 'restarting'
  | 'failed'
  | 'latest'
  | 'disabled'

function UpdateDialog({
  close,
  openUrl,
  checkUpdate,
  applyUpdate,
  getUpdateProgress,
}: {
  close: () => void
  openUrl: (url: string) => Promise<void>
  checkUpdate: () => Promise<UpdateCheckResult>
  applyUpdate: () => Promise<string>
  getUpdateProgress: () => Promise<number>
}) {
  const [phase, setPhase] = useState<UpdatePhase>('checking')
  const [result, setResult] = useState<UpdateCheckResult | null>(null)
  const [pct, setPct] = useState(0)
  const [error, setError] = useState<string | null>(null)
  const [attempt, setAttempt] = useState(0)

  const locked = phase === 'downloading' || phase === 'restarting'

  useEffect(() => {
    let cancelled = false
    setPhase('checking')
    setError(null)
    checkUpdate()
      .then((r) => {
        if (cancelled) return
        setResult(r)
        if (!r.enabled) {
          setPhase('disabled')
        } else if (r.has_update) {
          setPhase('available')
        } else {
          setPhase('latest')
        }
      })
      .catch((e) => {
        if (cancelled) return
        setError(String(e))
        setPhase('failed')
      })
    return () => {
      cancelled = true
    }
  }, [attempt])

  useEffect(() => {
    if (phase !== 'downloading') return
    const timer = setInterval(async () => {
      try {
        const p = await getUpdateProgress()
        if (p < 0) {
          setPhase('failed')
          return
        }
        if (p >= 110) {
          setPhase('restarting')
        } else {
          setPct(p)
        }
      } catch {
        // 忽略单次轮询抖动
      }
    }, 800)
    return () => clearInterval(timer)
  }, [phase])

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape' && !locked) close()
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [close, locked])

  const handleApply = async () => {
    setPhase('downloading')
    setPct(0)
    setError(null)
    try {
      await applyUpdate()
      setPhase('restarting')
    } catch (e) {
      setError(String(e))
      setPhase('failed')
    }
  }

  const openManual = () => {
    const url = result?.page_url || RELEASES_URL
    openUrl(url).catch(() => setError('无法打开发布页面，请稍后重试。'))
  }

  return (
    <div
      className="shade update-shade"
      onClick={(e) => {
        if (e.target === e.currentTarget && !locked) close()
      }}
    >
      <section className="dialog update-dialog" role="dialog" aria-labelledby="update-title">
        <div className="toolbar">
          <Download />
          <h2 id="update-title">
            {phase === 'available' ? '发现新版本' : '检查更新'}
          </h2>
          {!locked && (
            <button aria-label="关闭" onClick={close}>
              <X />
            </button>
          )}
        </div>

        {phase === 'checking' && (
          <div className="update-center">
            <p>正在检查更新…</p>
          </div>
        )}

        {phase === 'latest' && (
          <div className="update-center">
            <CheckCircle2 className="update-ok" />
            <strong>已是最新版本</strong>
            {result?.current_version && <small className="mono">{result.current_version}</small>}
          </div>
        )}

        {phase === 'disabled' && (
          <div className="update-center">
            <AlertCircle className="update-muted" />
            <p>开发构建未启用更新</p>
          </div>
        )}

        {phase === 'available' && result && (
          <div className="update-body">
            <p className="update-lead">
              {result.latest_version} 已就绪
              {result.asset_size > 0 ? `，大小约 ${fmtSize(result.asset_size)}` : ''}
            </p>
            <p className="update-ver mono">
              {result.current_version} → <b>{result.latest_version}</b>
            </p>
            {result.notes && (
              <details className="update-notes">
                <summary>更新日志</summary>
                <pre>{result.notes}</pre>
              </details>
            )}
            <div className="update-actions">
              <button type="button" className="outline" onClick={close}>
                稍后
              </button>
              {result.asset_name ? (
                <button type="button" className="primary" onClick={handleApply}>
                  <Download />
                  立即更新
                </button>
              ) : (
                <button type="button" className="primary" onClick={openManual}>
                  <ExternalLink />
                  手动下载
                </button>
              )}
            </div>
          </div>
        )}

        {phase === 'downloading' && (
          <div className="update-body">
            <p className="update-lead">
              {pct >= 100 ? '正在校验更新包…' : `下载中 ${pct}%`}
            </p>
            <div className="progress-track">
              <div className="progress-fill" style={{ width: `${Math.min(100, Math.max(0, pct))}%` }} />
            </div>
          </div>
        )}

        {phase === 'restarting' && (
          <div className="update-center">
            <p className="update-lead">即将重启完成更新…</p>
            <div className="progress-track">
              <div className="progress-fill pulse" style={{ width: '100%' }} />
            </div>
          </div>
        )}

        {phase === 'failed' && (
          <div className="update-body">
            <div className="update-err-head">
              <AlertCircle className="update-err" />
              <strong>更新失败</strong>
            </div>
            {error && <p className="update-err-msg">{error}</p>}
            <div className="update-actions">
              <button type="button" className="outline" onClick={() => setAttempt((n) => n + 1)}>
                <RefreshCw />
                重试
              </button>
              <button type="button" className="outline" onClick={openManual}>
                <ExternalLink />
                手动下载
              </button>
            </div>
          </div>
        )}
      </section>
    </div>
  )
}
