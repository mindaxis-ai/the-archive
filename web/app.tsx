import React,{useState as state,useEffect as effect} from 'react'
import {createRoot} from 'react-dom/client'
import {Search,Library,Settings2,FileText,Plus,ArrowRight,Trash2,RefreshCw,Layers,ChevronRight,ChevronDown,X,BookOpen,FolderOpen,Check,Database,Copy,FlaskConical,ShieldCheck,FolderKanban} from 'lucide-react'
import {PairDialog,type Pair,type MCPShare} from './pairing'
import {AboutDialog,type VersionInfo,type UpdateCheckResult} from './about'
import {KBView,type KnowledgeBase} from './kb'
import {ModelsDialog,defaultSettings,type AppSettings} from './models'
import './style.css'
type StageStatus='pending'|'running'|'ok'|'failed'|string
type Doc={ID:number;KBIDs:number[];KBNames:string[];Name:string;Kind:string;Version:number;Count:number;Ready:number;Date:string;Note:string;ParseEngine:string;ParseStatus:StageStatus;ChunkStatus:StageStatus;EmbedStatus:StageStatus;LastError:string}
type Block={ID:number;Doc:number;Version:number;Seq:number;Page:number;Line:number;ParentID:number;Title:string;Section:string;Body:string;ParentBody:string}
type Hit=Block&{Lex:number;Dense:number;Score:number;Similarity:number;Rank:number|null}
type Config={URL:string;Model:string;Token:string;RankURL:string;RankModel:string;RankToken:string;Enabled:boolean;Rank:boolean;Chat:boolean}
type ResponseQA={Kind:string;Warning:string;Sources:Hit[];Claims:{Text:string;Quote:string;Citation:number}[]|null}
type Service={
 Ask:(q:string,mode:string,scope:number,cfg:Config,gen:boolean,url:string,model:string)=>Promise<ResponseQA>
 AskInKB:(q:string,mode:string,kbID:number,scope:number,cfg:Config,gen:boolean,url:string,model:string)=>Promise<ResponseQA>
 LocateEvidence:(id:string)=>Promise<Block>
 Pairing:()=>Promise<Pair>
 StartBridge:(kbIDs:number[])=>Promise<Pair>
 StopBridge:()=>Promise<void>
 ListMCPShares:()=>Promise<MCPShare[]>
 SaveMCPShare:(name:string,kbIDs:number[])=>Promise<MCPShare>
 DeleteMCPShare:(id:number)=>Promise<void>
 Version:()=>Promise<VersionInfo>
 OpenExternal:(url:string)=>Promise<void>
 CheckUpdate:()=>Promise<UpdateCheckResult>
 ApplyUpdate:()=>Promise<string>
 UpdateProgress:()=>Promise<number>
 GetSettings:()=>Promise<AppSettings>
 SaveSettings:(s:AppSettings)=>Promise<void>
 ListKBs:()=>Promise<KnowledgeBase[]>
 CreateKB:(name:string,desc:string)=>Promise<KnowledgeBase>
 UpdateKB:(id:number,name:string,desc:string)=>Promise<void>
 DeleteKB:(id:number)=>Promise<void>
 MoveDoc:(docID:number,kbID:number)=>Promise<void>
 SetDocKBs:(docID:number,kbIDs:number[])=>Promise<void>
 SetKBDocs:(kbID:number,docIDs:number[])=>Promise<void>
 RebuildIndex:(id:number,c:Config)=>Promise<number>
 ImportToKB:(kbID:number)=>Promise<{Names:string[],Errors:string[]}>
 ExamplesToKB:(kbID:number)=>Promise<void>
 SearchInKB:(q:string,m:string,kbID:number,id:number,c:Config)=>Promise<{Hits:Hit[],Mode:string,Warning:string}>
 List:(c:Config)=>Promise<Doc[]>;Read:(id:number,v:number)=>Promise<Block[]>;Import:()=>Promise<{Names:string[],Errors:string[]}>;Examples:()=>Promise<void>;Delete:(id:number)=>Promise<void>;Refresh:(id:number)=>Promise<void>;Index:(id:number,c:Config)=>Promise<number>;Search:(q:string,m:string,id:number,c:Config)=>Promise<{Hits:Hit[],Mode:string,Warning:string}>;Models:(base:string,key:string)=>Promise<string[]>;TestEmbedding:(c:Config)=>Promise<number>}
const api=()=> (window as any).go.main.App as Service
const loc=(b:Block)=>b.Page?'第 '+b.Page+' 页':'第 '+b.Line+' 行'
const modes:Record<string,string>={local:'离线混合',lex:'关键词',hybrid:'语义混合',dense:'向量',rank:'关键词 + 重排'}
function settingsToCfg(s:AppSettings):{cfg:Config;chatURL:string;embedLabel:string;llmModel:string;llmEnabled:boolean;lm:boolean}{
 const resolveBase=(pid:string,mid:string)=>{
  const p=s.providers.find(x=>x.id===pid&&x.enabled)
  if(!p)return null
  const m=p.models.find(x=>x.id===mid&&x.baseURL?.trim())
  const base=(m?.baseURL||p.baseURL||'').trim().replace(/\/+$/,'')
  return base?{p,base}:null
 }
 const embedR=resolveBase(s.embed.providerID,s.embed.modelID)
 const rankR=resolveBase(s.rerank.providerID,s.rerank.modelID)
 const llmR=resolveBase(s.llm.providerID,s.llm.modelID)
 const embedURL=embedR?embedR.base+'/embeddings':''
 const rankIsChat=rankR?rankR.p.models.some(m=>m.id===s.rerank.modelID&&m.kind==='llm')||rankR.p.kind==='lm':false
 const rankURL=rankR?(rankIsChat?rankR.base+'/chat/completions':rankR.base.replace('/compatible-mode/v1','/compatible-api/v1')+'/reranks'):''
 const chatURL=llmR?llmR.base+'/chat/completions':''
 return {
  lm:embedR?embedR.p.kind==='lm':true,
  embedLabel:embedR?embedR.p.name:llmR?llmR.p.name:'仅本机',
  chatURL,
  llmModel:s.llm.modelID.trim(),
  llmEnabled:!!(llmR&&s.llm.modelID.trim()),
  cfg:{
   URL:embedURL,
   Model:s.embed.modelID.trim(),
   Token:embedR?embedR.p.apiKey.trim():'',
   RankURL:rankURL,
   RankModel:s.rerank.modelID.trim(),
   RankToken:rankR?rankR.p.apiKey.trim():'',
   Enabled:!!(embedR&&s.embed.modelID.trim()),
   Rank:!!(rankR&&s.rerank.modelID.trim()),
   Chat:rankIsChat
  }
 }
}
function App(){
 const [asking,askMode]=state(false),[answer,showAnswer]=state<ResponseQA|null>(null)
 const [pairing,showPair]=state(false),[info,pair]=state<Pair|null>(null),[shares,setShares]=state<MCPShare[]>([]),[about,showAbout]=state(false)
 const [kbs,setKBs]=state<KnowledgeBase[]>([]),[kb,setKB]=state(0),[kbTab,showKBTab]=state(false),[grouped,setGrouped]=state(true),[collapsed,setCollapsed]=state<Record<number,boolean>>({})
 const copy=async(s:string)=>{try{await (window as any).runtime.ClipboardSetText(s);N('已复制')}catch{N('无法复制，请检查剪贴板')}}
 effect(()=>{api().Pairing().then(pair).catch(e=>N(String(e)))},[])
 effect(()=>{api().GetSettings().then(setAppCfg).catch(()=>{})},[])
 effect(()=>{const off=(window as any).runtime?.EventsOn?.('open-about',()=>{N('');P(false);showAbout(true)});return ()=>{if(typeof off==='function')off()}},[])
 const [finding,setFinding]=state(false)
 const [docs,setDocs]=state<Doc[]>([]),[q,Q]=state(''),[mode,M]=state('local'),[scope,S]=state(0),[busy,B]=state(''),[msg,N]=state(''),[settings,P]=state(false),[appCfg,setAppCfg]=state<AppSettings>(defaultSettings)
 const [hits,H]=state<Hit[]|null>(null),[used,D]=state(''),[blocks,R]=state<Block[]>([]),[selected,A]=state(0),[focus,F]=state(0),[version,W]=state(0),[last,T]=state(''),[ready,Y]=state(false)
 const {cfg,chatURL,embedLabel,llmModel,llmEnabled,lm}=settingsToCfg(appCfg)
 const p={enable:cfg.Enabled,rerank:cfg.Rank,generate:llmEnabled,answer:llmModel}
 const doc=docs.find(d=>d.ID===selected)
 const kbDocs=kb?docs.filter(d=>(d.KBIDs||[]).includes(kb)):docs
 const scoped=scope?kbDocs.filter(d=>d.ID===scope):kbDocs
 const n=scoped.reduce((s,d)=>s+d.Count,0),indexed=scoped.reduce((s,d)=>s+d.Ready,0)
 async function load(){const [list,kbList,shareList]=await Promise.all([api().List(cfg),api().ListKBs(),api().ListMCPShares()]);setDocs(list||[]);setKBs(kbList||[]);setShares(shareList||[]);Y(true)}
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
 function addTo(targetKB:number){act('正在导入并解析…',async()=>{const r=await api().ImportToKB(targetKB||1);await load();if(r.Names?.length){clear();N('已处理 '+r.Names.length+' 份文档')}if(r.Errors?.length)N(r.Errors.join('；'))})}
 function add(){addTo(kb||1)}
 function demo(){act('正在准备示例…',async()=>{await api().ExamplesToKB(kb||1);await load();clear();Q(asking?'三审需要提交什么材料？':'三审');N('已添加 3 份示例。按回车试用。')})}
 function search(){if(!q.trim())return
  if(q.trim().startsWith('ev_')){
    act('定位证据',async()=>{const b=await api().LocateEvidence(q.trim());clear();S(b.Doc);askMode(false);await read(b.Doc,b.Version,b.ID);N('已定位到 '+loc(b))});return
  }
  if(['dense','hybrid'].includes(mode)&&!p.enable||mode==='rank'&&!p.rerank){N('请先在模型连接里启用对应接口');P(true);return}
  if(asking){
   if(p.generate&&!p.answer.trim()){P(true);N('请填写问答模型 ID');return}
   act('正在查找依据…',async()=>{
    const a=await api().AskInKB(q,mode,kb,scope,cfg,p.generate,chatURL,p.answer.trim())
    setFinding(true);showAnswer(a);T(q);D(mode);H(a.Sources||[])
    const h=a.Sources?.[(a.Claims?.[0]?.Citation||1)-1]
    if(h)await read(h.Doc,h.Version,h.ID);else{R([]);A(0)}
   });return
  }
  act('检索中…',async()=>{showAnswer(null);const r=await api().SearchInKB(q,mode,kb,scope,cfg);setFinding(true);H(r.Hits||[]);D(r.Mode);T(q);N(r.Warning);if(r.Hits?.length){let h=r.Hits[0];await read(h.Doc,h.Version,h.ID)}else{A(0);R([])}})}
 function index(d:Doc,force=false){
  if(!p.enable){P(true);return}
  if(!force&&d.Count>0&&d.Ready===d.Count){N('该文档当前版本已完成向量建库，无需重复构建');return}
  const prompt=force
   ?'该文档已完成向量建库，确定要清除现有向量并强制重新发送至 '+cfg.URL+' 重建吗？'
   :'将尚未建立向量的标题和正文片段发送至 '+cfg.URL+'。'+(lm?'请确认是可信设备。':'百炼普通 API 按量计费。')+'是否继续？'
  if(!confirm(prompt))return
  act(force?'强制重建向量…':'建立向量索引…',async()=>{try{let count=force?await api().RebuildIndex(d.ID,cfg):await api().Index(d.ID,cfg);N((force?'已重建 ':'已新增 ')+count+' 条向量')}finally{await load()}})
 }
 const offline=['local','lex'].includes(mode)
 return <div className="shell">
 <nav><div className="navlinks">
 <button className={!settings&&!about&&!kbTab&&!finding?'current':''} onClick={()=>{clear();showKBTab(false);askMode(false);setFinding(false);P(false);showAbout(false);Q('');N('')}}>我的藏书</button>
 <button className={!settings&&!about&&kbTab?'current':''} onClick={()=>{showKBTab(true);askMode(false);setFinding(false);P(false);showAbout(false);N('')}}>知识库</button>
 <button className={!settings&&!about&&!kbTab&&finding?'current':''} onClick={()=>{showKBTab(false);setFinding(true);P(false);showAbout(false);(document.querySelector('form input') as HTMLInputElement)?.focus();}}>检索与问答</button>
 <button onClick={()=>{P(false);showAbout(false);showPair(true)}}>炼丹炉{info?.Endpoint?' · 已共享':''}</button>
 <button className={settings?'current':''} onClick={()=>{N('');showAbout(false);P(true)}}>模型连接</button>
 </div><div className="navright"><div className="status"><i/>{!p.enable&&!p.rerank&&!p.generate?'仅本机':embedLabel}</div><button className={'outline nav-about '+(about?'on':'')} onClick={()=>{N('');P(false);showAbout(true)}}>关于</button><button className="primary" onClick={add}><Plus/>导入文档</button></div></nav>
 <main>{kbTab?<KBView kbs={kbs} docs={docs} embedEnabled={p.enable} create={async(name,desc)=>{await act('创建知识库',async()=>{await api().CreateKB(name,desc);await load();N('已创建知识库 '+name)})}} update={async(id,name,desc)=>{await act('更新知识库',async()=>{await api().UpdateKB(id,name,desc);await load();pair(await api().Pairing());N('已更新知识库')})}} remove={async(id)=>{await act('删除知识库',async()=>{await api().DeleteKB(id);if(kb===id)setKB(0);await load();pair(await api().Pairing());N('已删除知识库')})}} setKBDocs={async(kbID,docIDs)=>{await act('保存知识库关联',async()=>{await api().SetKBDocs(kbID,docIDs);await load();N('已更新知识库文档关联')})}} importToKB={id=>addTo(id)} openDoc={(docID,kbID)=>{showKBTab(false);setKB(kbID);clear();act('打开文档',()=>read(docID))}} searchInKB={kbID=>{showKBTab(false);setKB(kbID);clear();askMode(false);setFinding(true)}}/>:<>
 <header><div className="identity"><img src="./logo.png"/><div><h1>藏经阁</h1><small>{kbDocs.length} 份文档　·　{kbDocs.reduce((s,d)=>s+d.Count,0)} 个片段</small></div></div>
 <div className="stats"><button className="outline" onClick={demo}><FlaskConical/>练习资料</button>
 <label className="outline picker"><FolderKanban/><select aria-label="选择知识库" value={kb} onChange={e=>{const id=+e.target.value;clear();setKB(id)}}><option value={0}>全部知识库</option>{kbs.map(k=><option key={k.ID} value={k.ID}>{k.Name}</option>)}</select></label>
 <label className="outline picker"><Library/><select aria-label="选择检索范围" value={scope} onChange={e=>{const id=+e.target.value;clear();S(id);if(id)act('读取文档',()=>read(id))}}><option value={0}>全部资料</option>{kbDocs.map(d=><option key={d.ID} value={d.ID}>{d.Name}</option>)}</select></label></div></header>
 <form onSubmit={e=>{e.preventDefault();search()}}><Search/><input maxLength={250} value={q} onChange={e=>Q(e.target.value)} placeholder={asking?'向资料提问，例如「三审需要提交什么材料？」':scope?'在当前文档中查找…':'输入关键词或粘贴 ev_ 证据编号…'}/>{q&&<button type="button" onClick={()=>{Q('');showAnswer(null);H(null);F(0);setFinding(false)}}><X/></button>}
 <div className="mode-pill" role="group" aria-label="检索或问答"><button type="button" className={!asking?'on':''} onClick={()=>{askMode(false);showAnswer(null)}}>检索</button><button type="button" className={asking?'on':''} onClick={()=>{askMode(true);H(null);showAnswer(null)}}>问答</button></div>
 <select value={mode} onChange={e=>{M(e.target.value);showAnswer(null);H(null)}}>{Object.entries(modes).map(([k,v])=><option key={k} value={k}>{v}</option>)}</select><button disabled={!q.trim()} className="primary">{asking?'提问':'检索'} <ArrowRight/></button></form>
 <div className="hint">{asking&&<b>{p.generate?(lm?'LM Studio':'百炼付费')+' · 问题与最多 5 段原文将发往模型':'原文问答 · 可在模型连接中启用生成'}</b>}{offline?<><ShieldCheck/>{mode==='local'?'BM25 + 字符余弦 · RRF 融合':'SQLite FTS5'}</>:<><Layers/>{lm?'LM Studio':'百炼 · 按量计费'}　向量覆盖 {indexed}/{n}　{p.rerank?'检索将发送问题和候选正文重排':'查询将发送问题生成向量'}</>}</div>
 {!docs.length&&ready?<div className="empty"><img src="./logo.png"/><h2>从第一份资料开始</h2><p>导入 Markdown、TXT 或文字 PDF，<br/>检索命中段落，回到原文核对上下文。</p><div><button className="primary" onClick={add}><FolderOpen/>选择文件</button><button className="outline" onClick={demo}>试用示例库 <ChevronRight/></button></div></div>:
 <div className={'panes '+(doc?'split':'')}>
 <section className="results"><div className="sub">{hits?'找到 '+hits.length+' 个片段 · '+modes[used]:finding?'选择资料或输入检索内容':'馆藏文档'}{hits?<button onClick={()=>{showAnswer(null);H(null);F(0);setFinding(false)}}>返回列表</button>:<div className="view-switch"><button type="button" className={!grouped?'on':''} onClick={()=>setGrouped(false)}>全部</button><button type="button" className={grouped?'on':''} onClick={()=>setGrouped(true)}>分组</button></div>}</div>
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
 scoped.length===0?<p>当前筛选下暂无文档。</p>:
 grouped&&!kb&&!scope?kbs.map(group=>{
  const items=scoped.filter(d=>(d.KBIDs||[]).includes(group.ID))
  const isCollapsed=!!collapsed[group.ID]
  return <div key={group.ID} className="kb-group">
   <div className="kb-group-head">
    <button type="button" className="kb-group-toggle" onClick={()=>setCollapsed(c=>({...c,[group.ID]:!c[group.ID]}))}>
     {isCollapsed?<ChevronRight/>:<ChevronDown/>}
     <strong>{group.Name}</strong>
     <small>{items.length} 份</small>
    </button>
    <button type="button" className="link" onClick={()=>addTo(group.ID)}><Plus/>导入到此库</button>
   </div>
   {!isCollapsed&&(items.length?items.map(d=>{
    const embedSt=d.EmbedStatus==='failed'||d.EmbedStatus==='running'?d.EmbedStatus:(d.Count>0&&d.Ready===d.Count&&p.enable?'ok':d.EmbedStatus)
    return <button className={'doc '+(selected===d.ID?'picked':'')} key={group.ID+'-'+d.ID} onClick={()=>act('打开文档',()=>read(d.ID))}><span className="badge">{d.Kind||'DOC'}</span><div><strong>{d.Name}</strong><small>{d.Version>0?'V'+d.Version:'未生成版本'}　{d.Count} 个子块　{p.enable?'向量 '+d.Ready+'/'+d.Count:d.Date.slice(0,10)}{d.ParseEngine?'　·　'+d.ParseEngine:''}</small><div className="stages">{stagePill('解析',d.ParseStatus)}{stagePill('切块',d.ChunkStatus)}{stagePill('向量',embedSt)}</div>{d.LastError&&<small className="doc-err">{d.LastError}</small>}{d.Note&&<small>{d.Note}</small>}</div><ChevronRight/></button>
   }):<div className="kb-group-empty">暂无文档</div>)}
  </div>
 }):
 scoped.map(d=>{
  const embedSt=d.EmbedStatus==='failed'||d.EmbedStatus==='running'?d.EmbedStatus:(d.Count>0&&d.Ready===d.Count&&p.enable?'ok':d.EmbedStatus)
  return <button className={'doc '+(selected===d.ID?'picked':'')} key={d.ID} onClick={()=>act('打开文档',()=>read(d.ID))}><span className="badge">{d.Kind||'DOC'}</span><div><strong>{d.Name}</strong><small>{d.Version>0?'V'+d.Version:'未生成版本'}　{d.Count} 个子块　{p.enable?'向量 '+d.Ready+'/'+d.Count:d.Date.slice(0,10)}{d.ParseEngine?'　·　'+d.ParseEngine:''}</small><div className="stages">{(d.KBNames||[]).length?d.KBNames.map((n,i)=><span key={'k'+i} className="stage stage-kb">{n}</span>):<span className="stage stage-pending">未关联知识库</span>}{stagePill('解析',d.ParseStatus)}{stagePill('切块',d.ChunkStatus)}{stagePill('向量',embedSt)}</div>{d.LastError&&<small className="doc-err">{d.LastError}</small>}{d.Note&&<small>{d.Note}</small>}</div><ChevronRight/></button>
 })}
 {!answer&&hits?.length===0&&<p>没有匹配的证据。试试更短的词，或调整资料范围。</p>}
 </section>
 {doc&&<section className="reader">
 <div className="toolbar"><BookOpen/><strong title={doc.Name}>{doc.Name}</strong>
 {doc.Version>0&&<select value={version} onChange={e=>act('读取快照',()=>read(doc.ID,+e.target.value))}>{Array.from({length:doc.Version},(_,i)=>doc.Version-i).map(v=><option key={v} value={v}>V{v}{v===doc.Version?' 当前':''}</option>)}</select>}
 <button title="关闭" onClick={()=>{A(0);R([]);F(0)}}><X/></button></div>
 <div className="actions"><button onClick={()=>act('刷新文件',async()=>{await api().Refresh(doc.ID);await load();showAnswer(null);H(null);await read(doc.ID);N('已检查原文件，内容变化时自动创建新版本')})}><RefreshCw/>{doc.ParseStatus==='failed'||doc.ChunkStatus==='failed'?'重试':'更新'}</button>
 {doc.Count>0&&doc.Ready===doc.Count&&p.enable?<>
  <button disabled title="当前版本已完成向量建库"><Check/>已建向量</button>
  <button onClick={()=>index(doc,true)} disabled={doc.ParseStatus!=='ok'||doc.ChunkStatus!=='ok'||version!==doc.Version}><RefreshCw/>强制重建向量</button>
 </>:<button onClick={()=>index(doc,false)} disabled={doc.ParseStatus!=='ok'||doc.ChunkStatus!=='ok'||version!==doc.Version}><Layers/>建向量</button>}
 <button onClick={()=>{if(confirm('移除所有版本和索引？磁盘原件不受影响。'))act('删除中',async()=>{await api().Delete(doc.ID);clear();await load()})}}><Trash2/>移除</button></div>
 <div className="doc-kbs-bar"><span>所属知识库（可多选）：</span>{kbs.map(k=>{
  const on=(doc.KBIDs||[]).includes(k.ID)
  return <button key={k.ID} type="button" className={'kb-toggle '+(on?'on':'')} onClick={()=>{
   const next=on?(doc.KBIDs||[]).filter(x=>x!==k.ID):[...(doc.KBIDs||[]),k.ID]
   act('更新知识库关联',async()=>{await api().SetDocKBs(doc.ID,next);await load()})
  }}>{on&&<Check/>}{k.Name}</button>
 })}</div>
 <div className="paper">{doc.LastError&&<p className="doc-err">最近错误：{doc.LastError}</p>}{doc.Version>0&&version!==doc.Version&&<p>历史快照 · 不参与当前检索</p>}{blocks.map(b=><div className={focus===b.ID?'quote':''} key={b.ID} id={'b'+b.ID}>
 <div className="anchor">{loc(b)} · #{b.Seq}<button title="复制带出处的引用" onClick={async()=>{try{await (window as any).runtime.ClipboardSetText(b.Body+'\n〔'+b.Title+' · V'+b.Version+' · '+loc(b)+' · #'+b.Seq+'〕');N('已复制引用')}catch{N('请选中原文复制')}}}><Copy/>引用</button></div>
 <div className={b.Body.startsWith('#')?'heading':''}>{highlight(b.Body,last)}</div></div>)}</div></section>}
 </div>}
 </>}</main>
 {pairing&&<PairDialog kbs={kbs} initialKB={kb} info={info} shares={shares} close={()=>showPair(false)} copy={copy} start={kbIDs=>act('开启本机服务',async()=>{pair(await api().StartBridge(kbIDs));await load()})} stop={()=>act('撤销授权',async()=>{await api().StopBridge();pair(null);await load();showPair(false);N('已关闭 MCP 服务')})} saveShare={async(name,kbIDs)=>{await act('保存共享方案',async()=>{await api().SaveMCPShare(name,kbIDs);await load();N('已保存独立共享方案 '+name)})}} deleteShare={async(id)=>{await act('删除共享方案',async()=>{await api().DeleteMCPShare(id);await load();N('已删除共享方案')})}}/>}
 {about&&<AboutDialog close={()=>showAbout(false)} getVersion={()=>api().Version()} openUrl={u=>api().OpenExternal(u)} checkUpdate={()=>api().CheckUpdate()} applyUpdate={()=>api().ApplyUpdate()} getUpdateProgress={()=>api().UpdateProgress()} notify={N}/>}
 {settings&&<ModelsDialog initial={appCfg} close={()=>{P(false);N('')}} fetchModels={async(b,k)=>{try{const ids=await api().Models(b,k);N(ids.length?'已读取 '+ids.length+' 个模型，可在输入框下拉选择':'未发现模型');return ids}catch(e){N(String(e));return []}}} testEmbed={async(draft)=>{const {cfg:testCfg}=settingsToCfg(draft);await act('测试中',async()=>N('向量接口可用 · '+await api().TestEmbedding(testCfg)+' 维'))}} save={async(next)=>{await act('保存配置',async()=>{await api().SaveSettings(next);setAppCfg(next);P(false);N('供应商与模型配置已保存');const nextCfg=settingsToCfg(next).cfg;M(nextCfg.Enabled?'hybrid':nextCfg.Rank?'rank':'local');showAnswer(null);H(null)})}}/>}
 {busy&&<div className="shade busy">{busy}</div>}
 {msg&&<button className="notice" onClick={()=>N('')}>{msg}<X/></button>}
 </div>
}
const stageText:Record<string,string>={ok:'成功',failed:'失败',running:'进行中',pending:'未开始'}
function stagePill(label:string,st:StageStatus){
 const key=st||'pending'
 return <span className={'stage stage-'+key}>{label}·{stageText[key]||key}</span>
}
function highlight(text:string,q:string){
 if(!q.trim())return text
 const terms=Array.from(new Set(q.match(/[一-鿿]+|[a-zA-Z0-9]+/g)||[]))
 if(!terms.length)return text
 return text.split(new RegExp('('+terms.join('|')+')','ig')).map((s,i)=>i%2?<mark key={i}>{s}</mark>:s)
}
createRoot(document.getElementById('root')!).render(<App/>)
