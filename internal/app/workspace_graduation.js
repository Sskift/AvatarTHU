'use strict';

let graduationTimer, graduationBusy='', graduationVersion=0;

function graduationGroupRow(g){
 const courses=(g.courses||[]).map(c=>'<li>'+esc(c.name)+' <small>'+esc(c.code)+' · '+esc(c.credits)+' 学分 · '+esc(c.state)+'</small></li>').join('');
 const name=courses?'<details><summary>'+esc(g.name)+'</summary><ul>'+courses+'</ul></details>':esc(g.name);
 const status=badge(g.status,g.status==='已达标'?'good':g.status==='缺口'?'bad':g.status.includes('待')?'warn':'');
 const need=g.count?' · '+g.count+' 门':'';
 return '<tr><th scope="row">'+name+'</th><td>'+esc(g.required+need)+'</td><td>'+esc(g.earned+(g.count?' · '+g.completed+' 门':''))+
  '</td><td>'+esc(g.end+(g.count?' · '+g.end_count+' 门':''))+'</td><td>'+status+'</td></tr>';
}
function graduationResults(a){
 const issues=a.groups.filter(g=>['缺口','替代待认定','数据待核','待同步'].includes(g.status));
 const gaps=issues.filter(g=>g.status==='缺口').length;
 const metrics=[['方案页已记',a.recorded],['核对成绩后',a.earned],['本学期通过后',a.end],['论文通过后',a.final]];
 const heading=gaps?'仍有 '+gaps+' 个课组存在缺口':issues.length?'还有 '+issues.length+' 个课组待核实':
  a.final<a.required?'预计方案内总学分仍不足':'已读取的课组未发现其他缺口';
 const alternatives=(a.alternatives||[]).map(r=>'<div class="grad-relation"><strong>'+esc(r.group)+' · 替代待认定</strong>'+
  '<p>'+esc(r.name)+'（'+esc(r.from)+'，'+esc(r.credits)+' 学分） → '+esc(r.target)+'（'+esc(r.to)+'，'+esc(r.target_credits)+' 学分）</p>'+
  '<p class="quiet">教务处替代表预览第 '+esc(r.page)+' 页。'+(r.in_plan?'实际修读课已计入方案，请确认能否调组。':'请向院系确认能否办理替代。')+
  (r.covers?'若获认定可补足该组。':'即使获认定，该组仍有缺口。')+'未增加总学分。</p>'+
  (r.impacts||[]).map(g=>'<p>若转出，期末「'+esc(g.name)+'」剩 '+esc(g.remaining)+' / '+esc(g.required)+' 学分'+
  (g.min_count?'，'+esc(g.count)+' / '+esc(g.min_count)+' 门':'')+'，'+(g.met?'仍达标':'将有缺口')+'。</p>').join('')+'</div>').join('');
 const warnings=(a.warnings||[]).map(w=>'<li>'+esc(w)+'</li>').join('');
 const critical=a.groups.filter(g=>g.critical?.length).map(g=>'<li>'+esc(g.name)+' · '+esc(g.critical.join('、'))+'</li>').join('');
 const links=(a.sources||[]).filter(s=>safeLink(s.url)).map(s=>'<a target="_blank" rel="noreferrer" href="'+safeLink(s.url)+'">'+esc(s.name)+' ↗</a>').join('');
 const excerpts=(a.excerpts||[]).map(e=>'<details><summary>'+esc(e.source)+' · 预览第 '+esc(e.page)+' 页</summary><p>'+esc(e.text)+'</p></details>').join('');
 const table=groups=>'<div class="grad-table"><table><thead><tr><th>课组与课程</th><th>要求</th><th>已修</th><th>期末预计</th><th>判断</th></tr></thead><tbody>'+groups.map(graduationGroupRow).join('')+'</tbody></table></div>';
 const rest=a.groups.filter(g=>!issues.includes(g));
 return '<section class="panel"><div class="grad-heading"><h2>'+esc(heading)+'</h2>'+badge('要求 '+esc(a.required)+' 学分')+'</div>'+
  '<div class="grad-metrics">'+metrics.map(([name,v])=>'<div><span>'+name+'</span><strong>'+esc(v)+'</strong></div>').join('')+'</div>'+
  '<p class="quiet">假设本学期普通课全部通过。论文另计 '+esc(a.thesis)+' 学分，跨组课程只计一次总学分。独立体测与最终毕业资格仍需学校审核。</p>'+
  (critical?'<h3>以下课程若未通过，对应课组期末仍有缺口</h3><ul>'+critical+'</ul>':'')+
  (a.rule?'<p class="quiet">'+esc(a.rule)+'</p>':'')+(warnings?'<ul class="grad-warning">'+warnings+'</ul>':'')+'</section>'+
  (issues.length?'<section class="panel"><h2>需要跟进</h2>'+table(issues)+alternatives+'</section>':'')+
  '<section class="panel"><h2>其余课组</h2>'+table(rest)+'</section>'+
  '<section class="panel"><h2>核对依据</h2><div class="grad-sources">'+links+'</div>'+excerpts+'</section>';
}
function graduationAgents(s,busy){
 const names=harness(s.writer||overview.health.writer)+' 主写 · '+harness(s.reviewer||overview.health.reviewer)+' 复审';
 const labels={writing:'主写核对中',reviewing:'独立复审中',approved:'复审通过',rejected:'未通过复审',interrupted:'上次核对已中断',failed:'核对失败'};
 const state=labels[s.state];
 return '<section class="panel grad-agent"><div class="grad-heading"><h2>Agent 核对说明</h2>'+
  '<button id="grad-review" '+(busy?'disabled':'')+'>'+(s.state==='ready'?'生成并复审':'重新生成并复审')+'</button></div>'+
  '<p class="quiet">'+esc(names)+'。点击后将课程、学分及核算依据交给设置中的执行器，不含姓名、学号和原始成绩。</p>'+
  (state?'<p role="status">第 '+esc(s.round)+' 轮 · '+state+'</p>':'')+(s.error?'<p class="error">'+esc(s.error)+'</p>':'')+
  (s.state==='approved'?'<p class="grad-answer">'+esc(s.answer)+'</p>':'')+
  (s.reviews||[]).map(r=>'<details><summary>第 '+esc(r.round)+' 轮复审 · '+(r.approved?'通过':'退回')+'</summary><p class="grad-answer">'+esc(r.comments)+'</p></details>').join('')+'</section>';
}
async function showGraduation(){
 if(currentView!=='graduation')return;
 clearTimeout(graduationTimer);
 const version=++graduationVersion;
 const active=()=>currentView==='graduation'&&graduationVersion===version;
 const s=await api('/graduation');
 if(!active())return;
 const a=s.audit, running=['writing','reviewing'].includes(s.state), busy=running||!!graduationBusy;
 const desktop=window.avatarDesktop?.graduation;
 const label=a?esc(a.year+' 级 · '+a.major+' · '+(a.term||'学期待核')):'本科主修培养方案';
 const disabled=busy||!desktop?'disabled':'';
 const panel='<div class="grad-heading"><div><h2>'+label+'</h2><p class="quiet">'+(a?'上次核对于 '+esc(new Date(s.time).toLocaleString('zh-CN')):'使用独立的校内登录，核对时不弹出窗口。')+'</p></div>'+
  '<div class="actions"><button id="grad-login" '+disabled+'>登录教务</button><button id="grad-info" '+disabled+'>登录 info</button><button id="grad-collect" class="primary" '+disabled+'>'+(graduationBusy==='collect'?'正在读取教务数据…':'核对毕业要求')+'</button></div></div>';
 const intro='<section class="panel"><h2>核对已修、在选和仍需确认的课程</h2><p>首次使用请点击「登录教务」，在网络学堂打开「培养方案完成情况」，再点击「登录 info」完成校内认证。返回这里开始核对。核对时读取个人方案、成绩、课表和教务处替代关系，只在本机保存核算结果。</p><p class="quiet">不会选退课、申请替代、提交任何材料或发消息。</p></section>';
 const box=$('content');
 const key=[s.id,s.run,s.state,s.round,graduationBusy].join('/');
 if(box.dataset.graduationRender!==key||!$('grad-collect')){
  box.innerHTML='<div class="graduation">'+panel+(!desktop?'<p class="quiet">请从桌面 App 登录和查询。</p>':'')+
   (a?graduationResults(a)+graduationAgents(s,busy):intro)+'</div>';
  box.dataset.graduationRender=key;
 }
 const act=async action=>{
  if(graduationBusy||running)return;
  graduationBusy=action;error('');
  for(const el of box.querySelectorAll('.graduation button'))el.disabled=true;
  if(action==='collect')$('grad-collect').textContent='正在读取教务数据…';
  try{
   if(action==='review')await api('/graduation/review',{id:s.id});
   else await desktop(action);
  }catch(e){if(currentView==='graduation')error(e.message.replace(/^Error invoking remote method [^:]+:[^:]+: Error: /,''));}
  finally{
   graduationBusy='';box.dataset.graduationRender='';
   showGraduation().catch(e=>error(e.message));
  }
 };
 $('grad-login').onclick=()=>act('login');
 $('grad-info').onclick=()=>act('infoLogin');
 $('grad-collect').onclick=()=>act('collect');
 if(a)$('grad-review').onclick=()=>act('review');
 if(running)graduationTimer=setTimeout(()=>showGraduation().catch(e=>error(e.message)),2200);
}
