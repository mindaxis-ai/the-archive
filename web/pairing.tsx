import React,{useState} from 'react'
import {X,Copy,Cable} from 'lucide-react'

export type Pair={Endpoint:string; Token:string; Doc:number; Name:string; Version:number}
export function PairDialog({docs,info,close,start,stop,copy,initial}:{
 docs:{ID:number;Version:number;Name:string}[];info:Pair|null;close:()=>void;start:(id:number)=>void;stop:()=>void;copy:(s:string)=>void;initial:number
}){
 const [id,setID]=useState(initial || docs[0]?.ID || 0)
 const [consent,accept]=useState(false)
 const current=docs.find(d=>d.ID===info?.Doc)
 return <div className="shade"><section className="dialog pair" role="dialog" aria-label="炼丹炉连接">
 <div className="toolbar"><Cable/><h2>连接炼丹炉</h2><button onClick={close}><X/></button></div>
 {info?.Endpoint?<><p><b>{info.Name} · V{info.Version}</b>　{current?.Version===info.Version?'已开启只读共享':'版本已失效，请撤销后重新授权'}</p>
 <button className="outline" onClick={()=>copy(info.Endpoint)}><Copy/>{info.Endpoint}</button>
 <button className="outline" onClick={()=>copy(info.Token)}><Copy/>复制本次访问令牌</button>
 <p>令牌只在本次运行有效。撤销后现有令牌立即失效。重启后需重新配对。将炼丹炉返回的 ev_ 编号粘贴到检索框，可跳到对应原文。</p>
 <button className="primary" onClick={stop}>撤销授权并关闭服务</button></>:<>
 <p>只共享一份文档的当前版本。工具只读，仅通过本机回环地址接受授权请求。更新或移除这份资料后需重新授权。</p>
 <label>共享文档<select value={id} onChange={e=>{setID(+e.target.value);accept(false)}}>{docs.map(d=><option key={d.ID} value={d.ID}>{d.Name} · V{d.Version}</option>)}</select></label>
 <label><input type="checkbox" checked={consent} onChange={e=>accept(e.target.checked)}/>允许炼丹炉读取所选文档。若道友调用云端模型，原文可能外发。</label>
 <button className="primary" disabled={!consent||!id} onClick={()=>start(id)}>{id?'开启本机 MCP':'请先添加文档'}</button></>}
 <h3>在炼丹炉里完成配对</h3>
 <ol><li>打开目标道友的 MCP 设置，填入服务地址和令牌，点击连接。</li><li>勾选 archive_search 和 archive_read 后保存。若使用技能，也要在技能中放行工具。</li><li>进入单人会话，批准检索和回读。可用示例《教材送审指南》提问。</li></ol>
 <button className="link" onClick={()=>copy('用 archive_search 搜索“三审”，再用 archive_read 读取相邻两段。只根据原文说明需交哪些材料，附文档名、版本、段落和 evidence_id。')}>复制示例提问 <Copy/></button>
 </section></div>
}
