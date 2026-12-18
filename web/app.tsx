import React,{useState as state,useEffect as effect} from 'react'
import {createRoot} from 'react-dom/client'
import {Search,Library,Settings2,FileText,Plus,ArrowRight,Trash2,RefreshCw,Layers,ChevronRight,X,BookOpen,FolderOpen,Check,Database,Copy,FlaskConical,ShieldCheck} from 'lucide-react'
import {PairDialog,type Pair} from './pairing'
import {AboutDialog,type VersionInfo,type UpdateCheckResult} from './about'
import './style.css'
type Doc={ID:number;Name:string;Kind:string;Version:number;Count:number;Ready:number;Date:string;Note:string}
type Block={ID:number;Doc:number;Version:number;Seq:number;Title:string;Section:string;Body:string;Page:number;Line:number}
type Hit=Block&{Lex:number;Dense:number;Score:number;Similarity:number;Rank:number|null}
type Config={URL:string;Model:string;Token:string;RankURL:string;RankModel:string;RankToken:string;Enabled:boolean;Rank:boolean;Chat:boolean}
type ResponseQA={Kind:string;Warning:string;Sources:Hit[];Claims:{Text:string;Quote:string;Citation:number}[]|null}
type Service={
 Ask:(q:string,mode:string,scope:number,cfg:Config,gen:boolean,url:string,model:string)=>Promise<ResponseQA>
 LocateEvidence:(id:string)=>Promise<Block>
 Pairing:()=>Promise<Pair>
 StartBridge:(id:number)=>Promise<Pair>
 StopBridge:()=>Promise<void>
 Version:()=>Promise<VersionInfo>
 OpenExternal:(url:string)=>Promise<void>
 CheckUpdate:()=>Promise<UpdateCheckResult>
 ApplyUpdate:()=>Promise<string>
 UpdateProgress:()=>Promise<number>
 List:(c:Config)=>Promise<Doc[]>;Read:(id:number,v:number)=>Promise<Block[]>;Import:()=>Promise<{Names:string[],Errors:string[]}>;Examples:()=>Promise<void>;Delete:(id:number)=>Promise<void>;Refresh:(id:number)=>Promise<void>;Index:(id:number,c:Config)=>Promise<number>;Search:(q:string,m:string,id:number,c:Config)=>Promise<{Hits:Hit[],Mode:string,Warning:string}>;Models:(base:string,key:string)=>Promise<string[]>;TestEmbedding:(c:Config)=>Promise<number>}
const api=()=> (window as any).go.main.App as Service
const defaults={lm:{base:'http://127.0.0.1:1234/v1',key:'',embed:'',rank:'',enable:false,rerank:false,generate:false,answer:''},ali:{base:'',key:'',embed:'text-embedding-v4',rank:'qwen3-rerank',enable:false,rerank:false,generate:false,answer:''}}
const loc=(b:Block)=>b.Page?'第 '+b.Page+' 页':'第 '+b.Line+' 行'
const modes:Record<string,string>={local:'离线混合',lex:'关键词',hybrid:'语义混合',dense:'向量',rank:'关键词 + 重排'}
function App(){
 const [asking,askMode]=state(false),[answer,showAnswer]=state<ResponseQA|null>(null)
 const [pairing,showPair]=state(false),[info,pair]=state<Pair|null>(null),[about,showAbout]=state(false)
 const copy=async(s:string)=>{try{await (window as any).runtime.ClipboardSetText(s);N('已复制')}catch{N('无法复制，请检查剪贴板')}}
 effect(()=>{api().Pairing().then(pair).catch(e=>N(String(e)))},[])
 const [finding,setFinding]=state(false)
 const [docs,setDocs]=state<Doc[]>([]),[q,Q]=state(''),[mode,M]=state('local'),[scope,S]=state(0),[busy,B]=state(''),[msg,N]=state(''),[settings,P]=state(false),[provider,V]=state<'lm'|'ali'>('lm'),[profiles,U]=state(defaults),[models,L]=state<string[]>([])
 const [hits,H]=state<Hit[]|null>(null),[used,D]=state(''),[blocks,R]=state<Block[]>([]),[selected,A]=state(0),[focus,F]=state(0),[version,W]=state(0),[last,T]=state(''),[ready,Y]=state(false)
 const lm=provider==='lm',p=profiles[provider]
 const edit=(values:Partial<typeof p>)=>U({...profiles,[provider]:{...p,...values}})
 const base=lm?p.base.trim().replace(/\/+$/,''):'https://'+p.base.trim()+'.cn-beijing.maas.aliyuncs.com'
 const cfg:Config={URL:base+(lm?'/embeddings':'/compatible-mode/v1/embeddings'),Model:p.embed.trim(),Token:p.key.trim(),RankURL:base+(lm?'/chat/completions':'/compatible-api/v1/reranks'),RankModel:p.rank.trim(),RankToken:p.key.trim(),Enabled:p.enable,Rank:p.rerank,Chat:lm}
 const doc=docs.find(d=>d.ID===selected)
 const scoped=scope?docs.filter(d=>d.ID===scope):docs
 const n=scoped.reduce((s,d)=>s+d.Count,0),indexed=scoped.reduce((s,d)=>s+d.Ready,0)
 async function load(){const list=await api().List(cfg);setDocs(list||[]);Y(true)}
 async function act(label:string,task:()=>Promise<void>){
  if(busy)return
  B(label);N('')
  try{await task()}catch(err){N(String(err))}finally{B('')}
 }
 effect(()=>{load().catch(e=>N(String(e)))},[cfg.URL,cfg.Model])
 effect(()=>{if(focus)document.getElementById('b'+focus)?.scrollIntoView({block:'center'});else document.querySelector('.paper')?.scrollTo(0,0)},[blocks,focus])
 effect(()=>{if(msg){const t=setTimeout(()=>N(''),5000);return ()=>clearTimeout(t)}},[msg])
 function clear(){setFinding(false);R([]);A(0);F(0);showAnswer(null);H(null);T('');S(0)}
 async function read(id:number,v=0,bid=0){const rows=await api().Read(id,v);R(rows||[]);A(id);F(bid);W(rows?.[0]?.Version||0)}
 function add(){act('正在导入并解析…',async()=>{const r=await api().Import();await load();if(r.Names?.length){clear();N('已处理 '+r.Names.length+' 份文档')}if(r.Errors?.length)N(r.Errors.join('；'))})}
 function demo(){act('正在准备示例…',async()=>{await api().Examples();await load();clear();Q(asking?'三审需要提交什么材料？':'三审');N('已添加 3 份示例。按回车试用。')})}
 function search(){if(!q.trim())return
  if(q.trim().startsWith('ev_')){
    act('定位证据',async()=>{const b=await api().LocateEvidence(q.trim());clear();S(b.Doc);askMode(false);await read(b.Doc,b.Version,b.ID);N('已定位到 '+loc(b))});return
  }
  if(['dense','hybrid'].includes(mode)&&!p.enable||mode==='rank'&&!p.rerank){N('请先在模型连接里启用对应接口');P(true);return}
  if(asking){
   const url=base+(lm?'/chat/completions':'/compatible-mode/v1/chat/completions')
   if(p.generate&&!p.answer.trim()){P(true);N('请填写问答模型 ID');return}
   act('正在查找依据…',async()=>{
    const a=await api().Ask(q,mode,scope,cfg,p.generate,url,p.answer.trim())
    setFinding(true);showAnswer(a);T(q);D(mode);H(a.Sources||[])
    const h=a.Sources?.[(a.Claims?.[0]?.Citation||1)-1]
    if(h)await read(h.Doc,h.Version,h.ID);else{R([]);A(0)}
   });return
  }
  act('检索中…',async()=>{showAnswer(null);const r=await api().Search(q,mode,scope,cfg);setFinding(true);H(r.Hits||[]);D(r.Mode);T(q);N(r.Warning);if(r.Hits?.length){let h=r.Hits[0];await read(h.Doc,h.Version,h.ID)}else{A(0);R([])}})}
 function index(d:Doc){
  if(!p.enable){P(true);return}
  if(!confirm('将尚未建立向量的标题和正文片段发送至 '+cfg.URL+'。'+(lm?'请确认是可信设备。':'百炼普通 API 按量计费。')+'是否继续？'))return
  act('建立向量索引…',async()=>{try{let count=await api().Index(d.ID,cfg);N('已新增 '+count+' 条向量')}finally{await load()}})
 }
 const offline=['local','lex'].includes(mode)
 return <div className="shell">
 <nav><div className="navlinks">
 <button className={!settings&&!about&&!finding&&!asking?'current':''} onClick={()=>{clear();askMode(false);setFinding(false);P(false);showAbout(false);Q('');N('')}}>我的藏书</button>
 <button className={!settings&&!about&&finding&&!asking?'current':''} onClick={()=>{askMode(false);showAnswer(null);setFinding(true);P(false);showAbout(false);(document.querySelector('form input') as HTMLInputElement)?.focus();}}>知识检索</button>
 <button className={!settings&&!about&&asking?'current':''} onClick={()=>{askMode(true);H(null);showAnswer(null);setFinding(true);P(false);showAbout(false);(document.querySelector('form input') as HTMLInputElement)?.focus()}}>知识问答</button>
 <button onClick={()=>{P(false);showAbout(false);showPair(true)}}>炼丹炉{info?.Endpoint?' · 已共享':''}</button>
 <button className={settings?'current':''} onClick={()=>{N('');showAbout(false);P(true)}}>模型连接</button>
 <button className={about?'current':''} onClick={()=>{N('');P(false);showAbout(true)}}>关于</button>
 </div><div className="navright"><div className="status"><i/>{!p.enable&&!p.rerank&&!p.generate?'仅本机':lm?'LM Studio':'百炼普通 API'}</div><button className="primary" onClick={add}><Plus/>导入文档</button></div></nav>
 <main><header><div className="identity"><img src="./logo.png"/><div><h1>藏经阁</h1><small>{docs.length} 份文档　·　{docs.reduce((s,d)=>s+d.Count,0)} 个片段</small></div></div>
 <div className="stats"><button className="outline" onClick={demo}><FlaskConical/>练习资料</button>
 <label className="outline picker"><Library/><select aria-label="选择检索范围" value={scope} onChange={e=>{const id=+e.target.value;clear();S(id);if(id)act('读取文档',()=>read(id))}}><option value={0}>全部资料</option>{docs.map(d=><option key={d.ID} value={d.ID}>{d.Name}</option>)}</select></label></div></header>
 <form onSubmit={e=>{e.preventDefault();search()}}><Search/><input maxLength={250} value={q} onChange={e=>Q(e.target.value)} placeholder={asking?'向资料提问，例如「三审需要提交什么材料？」':scope?'在当前文档中查找…':'输入关键词或粘贴 ev_ 证据编号…'}/>{q&&<button type="button" onClick={()=>{Q('');showAnswer(null);H(null);F(0);setFinding(false)}}><X/></button>}
 <select value={mode} onChange={e=>{M(e.target.value);showAnswer(null);H(null)}}>{Object.entries(modes).map(([k,v])=><option key={k} value={k}>{v}</option>)}</select><button disabled={!q.trim()} className="primary">{asking?'提问':'检索'} <ArrowRight/></button></form>
 <div className="hint">{asking&&<b>{p.generate?(lm?'LM Studio':'百炼付费')+' · 问题与最多 5 段原文将发往模型':'原文问答 · 可在模型连接中启用生成'}</b>}{offline?<><ShieldCheck/>{mode==='local'?'BM25 + 字符余弦 · RRF 融合':'SQLite FTS5'}</>:<><Layers/>{lm?'LM Studio':'百炼 · 按量计费'}　向量覆盖 {indexed}/{n}　{p.rerank?'检索将发送问题和候选正文重排':'查询将发送问题生成向量'}</>}</div>
 {!docs.length&&ready?<div className="empty"><img src="./logo.png"/><h2>从第一份资料开始</h2><p>导入 Markdown、TXT 或文字 PDF，<br/>检索命中段落，回到原文核对上下文。</p><div><button className="primary" onClick={add}><FolderOpen/>选择文件</button><button className="outline" onClick={demo}>试用示例库 <ChevronRight/></button></div></div>:
 <div className={'panes '+(doc?'split':'')}>
 <section className="results"><div className="sub">{hits?'找到 '+hits.length+' 个片段 · '+modes[used]:finding?'选择资料或输入检索内容':'馆藏文档'}{hits&&<button onClick={()=>{showAnswer(null);H(null);F(0);setFinding(false)}}>返回列表</button>}</div>
  {answer&&<div className="answer">
 <small>{answer.Kind} · {last}</small>
 {answer.Warning&&<p>{answer.Warning}</p>}
 {answer.Claims?.map((claim,i)=>{
 const h=answer.Sources[claim.Citation-1]
 return <div key={i}><p>{claim.Text}</p><button title={claim.Quote} className="link" onClick={()=>act('打开出处',()=>read(h.Doc,h.Version,h.ID))}><BookOpen/>[{claim.Citation}] {h.Title} · V{h.Version} · {loc(h)}</button></div>})}
 {!answer.Claims?.length&&<p>资料不足，无法根据已检索的证据回答。</p>}
 {answer.Claims?.length?<button className="link" onClick={()=>copy(answer.Claims!.map(c=>{const h=answer.Sources[c.Citation-1];return c.Text+' 〔'+h.Title+' · V'+h.Version+' · '+loc(h)+' · #'+h.Seq+'〕'}).join('\n'))}><Copy/>复制回答与出处</button>:null}
 </div>}
 {hits?hits.map(h=><button key={h.ID} className={'hit '+(focus===h.ID?'picked':'')} onClick={()=>act('打开证据',()=>read(h.Doc,h.Version,h.ID))}>
 <strong>{h.Title}</strong><small>V{h.Version} · {loc(h)} · #{h.Seq}</small><p>{h.Body}</p>
 <div>{h.Lex>0&&<b>词 #{h.Lex}</b>}{h.Dense>0&&<b>{used==='local'?'字符':'向量'} #{h.Dense} · {h.Similarity.toFixed(3)}</b>}<b>RRF {h.Score.toFixed(4)}</b>{h.Rank!=null&&<b>重排 {h.Rank.toFixed(3)}</b>}</div></button>):
 scoped.map(d=><button className={'doc '+(selected===d.ID?'picked':'')} key={d.ID} onClick={()=>act('打开文档',()=>read(d.ID))}><span className="badge">{d.Kind}</span><div><strong>{d.Name}</strong><small>V{d.Version}　{d.Count} 个片段　{p.enable?'向量 '+d.Ready+'/'+d.Count:d.Date.slice(0,10)}</small>{d.Note&&<small>{d.Note}</small>}</div><ChevronRight/></button>)}
 {!answer&&hits?.length===0&&<p>没有匹配的证据。试试更短的词，或调整资料范围。</p>}
 </section>
 {doc&&<section className="reader">
 <div className="toolbar"><BookOpen/><strong title={doc.Name}>{doc.Name}</strong>
 <select value={version} onChange={e=>act('读取快照',()=>read(doc.ID,+e.target.value))}>{Array.from({length:doc.Version},(_,i)=>doc.Version-i).map(v=><option key={v} value={v}>V{v}{v===doc.Version?' 当前':''}</option>)}</select>
 <button title="关闭" onClick={()=>{A(0);R([]);F(0)}}><X/></button></div>
 <div className="actions"><button onClick={()=>act('刷新文件',async()=>{await api().Refresh(doc.ID);await load();showAnswer(null);H(null);await read(doc.ID);N('已检查原文件，内容变化时自动创建新版本')})}><RefreshCw/>更新</button>
 <button onClick={()=>index(doc)} disabled={version!==doc.Version}><Layers/>建向量</button>
 <button onClick={()=>{if(confirm('移除所有版本和索引？磁盘原件不受影响。'))act('删除中',async()=>{await api().Delete(doc.ID);clear();await load()})}}><Trash2/>移除</button></div>
 <div className="paper">{version!==doc.Version&&<p>历史快照 · 不参与当前检索</p>}{blocks.map(b=><div className={focus===b.ID?'quote':''} key={b.ID} id={'b'+b.ID}>
 <div className="anchor">{loc(b)} · #{b.Seq}<button title="复制带出处的引用" onClick={async()=>{try{await (window as any).runtime.ClipboardSetText(b.Body+'\n〔'+b.Title+' · V'+b.Version+' · '+loc(b)+' · #'+b.Seq+'〕');N('已复制引用')}catch{N('请选中原文复制')}}}><Copy/>引用</button></div>
 <div className={b.Body.startsWith('#')?'heading':''}>{highlight(b.Body,last)}</div></div>)}</div></section>}
 </div>}
 </main>
 {pairing&&<PairDialog docs={docs} initial={selected||scope} info={info} close={()=>showPair(false)} copy={copy} start={id=>act('开启本机服务',async()=>pair(await api().StartBridge(id)))} stop={()=>act('撤销授权',async()=>{await api().StopBridge();pair(null);showPair(false);N('已关闭 MCP 服务')})}/>}
 {about&&<AboutDialog close={()=>showAbout(false)} getVersion={()=>api().Version()} openUrl={u=>api().OpenExternal(u)} checkUpdate={()=>api().CheckUpdate()} applyUpdate={()=>api().ApplyUpdate()} getUpdateProgress={()=>api().UpdateProgress()} notify={N}/>}
 {settings&&<div className="shade"><div className="dialog"><div className="toolbar"><h2>模型连接</h2><button onClick={()=>{P(false);N('')}}><X/></button></div>
 <div className="tabs">{(['lm','ali'] as const).map(k=><button className={provider===k?'on':''} key={k} onClick={()=>{V(k);L([]);N('')}}>{k==='lm'?'LM Studio':'阿里云百炼'}</button>)}</div>
 <p>{lm?'支持本机或 Windows 内网 IP。远端 HTTP 为明文，仅在可信局域网中使用。':'北京地域普通 API，按量计费。不支持 Token Plan 专用 Key。'}</p>
 <label>{lm?'Base URL · 例如 http://192.168.1.20:1234/v1':'北京业务空间 ID · WorkspaceId'}<input value={p.base} onChange={e=>{edit({base:e.target.value,enable:false,rerank:false,generate:false,key:''});L([])}}/></label>
 <label>API Key {lm?'（未开认证可留空）':''}<input type="password" autoComplete="off" value={p.key} onChange={e=>edit({key:e.target.value})}/></label>
 {lm&&<button className="link" onClick={()=>act('连接中',async()=>{const ids=await api().Models(base,p.key);L(ids);N(ids.length?'模型列表已读取，请选择用途对应的模型':'未发现模型')})}>读取模型列表</button>}
 <datalist id="models">{models.map(id=><option key={id}>{id}</option>)}</datalist>
 <label><input type="checkbox" checked={p.enable} onChange={e=>edit({enable:e.target.checked})}/>允许查询和手动建库发送文本到 Embedding 接口</label>
 <label>向量模型 ID<input list="models" placeholder="填写已加载的 embedding 模型标识" value={p.embed} onChange={e=>edit({embed:e.target.value})}/></label>
 <button className="link" disabled={!p.enable} onClick={()=>act('测试中',async()=>N('向量接口可用 · '+await api().TestEmbedding(cfg)+' 维'))}>发送短文本测试向量接口</button>
 <label><input type="checkbox" checked={p.rerank} onChange={e=>edit({rerank:e.target.checked})}/>允许发送问题及最多 12 个候选段落重排</label>
 <label>{lm?'对话模型 ID · 用 JSON 打分':'重排模型 ID'}<input list="models" value={p.rank} onChange={e=>edit({rank:e.target.value})}/></label>
 <label><input type="checkbox" checked={p.generate} onChange={e=>edit({generate:e.target.checked})}/>允许问答发送问题和最多 5 条证据给对话模型</label>
 <label>问答模型 ID<input list="models" placeholder={lm?'填写对话模型标识':'例如 qwen-plus'} value={p.answer} onChange={e=>edit({answer:e.target.value})}/></label>
 <p>配置仅在本次启动有效。导入始终离线。打开文档点「建向量」后选择「语义混合」。只有对话模型时可选「关键词 + 重排」。</p>
 <button className="primary" onClick={()=>{P(false);N('');M(p.enable?'hybrid':p.rerank?'rank':'local');showAnswer(null);H(null)}}><Check/>完成</button></div></div>}
 {busy&&<div className="shade busy">{busy}</div>}
 {msg&&<button className="notice" onClick={()=>N('')}>{msg}<X/></button>}
 </div>
}
function highlight(text:string,q:string){
 if(!q.trim())return text
 const terms=Array.from(new Set(q.match(/[一-鿿]+|[a-zA-Z0-9]+/g)||[]))
 if(!terms.length)return text
 return text.split(new RegExp('('+terms.join('|')+')','ig')).map((s,i)=>i%2?<mark key={i}>{s}</mark>:s)
}
createRoot(document.getElementById('root')!).render(<App/>)
