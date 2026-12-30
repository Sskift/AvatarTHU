'use strict';

// Only first-party navigation links. The renderer cannot supply URLs, scripts,
// profile paths or file IDs. Do not share cookies with the homework worker.
const info = 'https://info.tsinghua.edu.cn/f/';
const school = 'https://zhjw.cic.tsinghua.edu.cn/';
const notice = info + 'info/xxfb_fg/xnzx/template/detail?xxid=';
const routes = {
  login: 'https://learn.tsinghua.edu.cn/f/login',
  infoLogin: 'https://info.tsinghua.edu.cn/',
  learn: 'https://learn.tsinghua.edu.cn/f/wlxt/index/course/student/',
  profile: school + 'jhBks.vjhBksPyfabBs.do?url=/jhBks.vjhBksPyfabBs.do&theRole=&pathContent=个人培养方案&m=grPyfabks&theModule=pyfa',
  plan: school + 'jhBks.by_fascjgmxb_gr.do?url=/jhBks.by_fascjgmxb_gr.do&xsViewFlag=pyfa&m=queryFaScjgmx_gr&pathContent=培养方案完成情况',
  grades: school + 'cj.cjCjbAll.do?url=/cj.cjCjbAll.do&m=bks_yxkccj',
  schedule: school + 'portal3rd.do?url=/portal3rd.do&m=bks_yjkbSearch',
  handbook: notice + '3428ae959bf3420e8b2d12ca428d5c75',
  replacements: notice + '8424048dab8cc3bdca674ec7d272dcec'
};
function campus(raw) {
  try {
    const u = new URL(raw);
    return u.protocol === 'https:' && !u.port && !u.username && !u.password &&
      (u.hostname === 'tsinghua.edu.cn' || u.hostname.endsWith('.tsinghua.edu.cn'));
  } catch { return false; }
}
function fileID(href) {
  if (!href?.startsWith(info + 'wj/openNewWindow?')) return '';
  const id = new URL(href).searchParams.get('fileId');
  return /^[A-Za-z0-9_-]{1,180}$/.test(id || '') ? id : '';
}
const clean = s => String(s ?? '').replace(/\s+/g, '');
function amount(value, optional = false) {
  const s = clean(value);
  if (!s && optional) return 0;
  if (!/^\d+(?:\.\d+)?$/.test(s)) throw new Error('课程学分或门数格式变更，请检查教务页面。');
  return Number(s);
}
function result(value) {
  const grade = clean(value).toUpperCase();
  if (grade === 'EX' || grade === '免修') return 'exempt';
  if (/^(?:[ABCD][+-]?|P|通过|合格|及格|优|良|中)$/.test(grade) ||
      (/^\d+(?:\.\d+)?$/.test(grade) && Number(grade) >= 60 && Number(grade) <= 100)) return 'passed';
  return grade === '选课' ? 'selected' : 'missing';
}
function course(code, name, credits, grade) {
  return {code:clean(code), name:name.trim(), credits:amount(credits), state:result(grade)};
}
function tableAfter(rows, header) {
  const pos = rows.findIndex(r => r.map(clean).join('|') === header);
  if (pos < 0) throw new Error('教务表头不匹配，请确认已登录本科教务系统。');
  return rows.slice(pos + 1);
}
function completion(rows) {
  const groups = [];
  const body = tableAfter(rows,'课程属性|课组名|课程号|课程名|学分|成绩|绩点|应修学分|完成学分|应修门数|完成门数|是否完成');
  for (const row of body) {
    if ((row.length === 10 && clean(row[0]) === '课程号') || row.join('').includes('培养方案外课程完成总学分')) break;
    const r = row.map(clean);
    let cells = r;
    if (r.length === 11 || r.length === 12) {
      const [name, code, title, credits, grade,, required, recorded, count, completed, met] = r.slice(-11);
      if (!name || !['是','否'].includes(met)) throw new Error('培养方案课组信息不完整。');
      groups.push({name, required:amount(required,true), recorded:amount(recorded), count:amount(count,true),
        completed:amount(completed,true), met:met==='是', courses:[]});
      cells = [code,title,credits,grade];
    } else if (r.length !== 5) {
      if (r.length <= 1) continue;
      throw new Error('培养方案明细格式变化，无法安全核算。');
    }
    if (cells[0] && groups.length) groups.at(-1).courses.push(course(...cells));
  }
  if (!groups.length) throw new Error('未读取到个人课组。');
  return groups;
}
function transcript(rows) {
  const passed = [];
  for (const r of tableAfter(rows,'课程号|课序号|课程名|学分|学时|成绩|绩点|替代课程|课程属性|特殊课程标志|学年学期|考试时间')) {
    if (r.join('').includes('必修课总学分') || r[0] === '课程号') break;
    if (r.length !== 12) {
      if (/^[A-Za-z0-9]{8,12}$/.test(clean(r[0]))) throw new Error('成绩表列数已变更。');
      continue;
    }
    const c = course(r[0],r[2],r[3],r[5]);
    if (['passed','exempt'].includes(c.state)) passed.push(c);
  }
  return passed;
}
function catalogue(rows) {
  const map = Object.create(null);
  let group;
  for (const row of tableAfter(rows,'所属课组|课程属性|课程号|课程名|学分')) {
    if (row.length === 5) group = clean(row[0]);
    else if (row.length !== 3) continue;
    if (group && row.at(-3)) (map[group] ??= []).push(clean(row.at(-3)));
  }
  if (!Object.keys(map).length) throw new Error('未找到课组目录');
  return map;
}
function profile(page) {
  const primary = page.rows.filter(r => r.length >= 5 && clean(r[3]) === '主修');
  if (primary.length !== 1) throw new Error('无法唯一确定主修方案，请检查个人培养方案。');
  const [year, department, major,, required] = primary[0];
  const url = page.links.find(([n,u]) => clean(n) === clean(major) && u.startsWith(school+'jhBks.vjhBksPyfakzbBs.do?'))?.[1];
  const planID = url && new URL(url).searchParams.get('fajhh');
  if (!/^\d+$/.test(planID || '')) throw new Error('未找到主修课程目录。');
  return {year:clean(year),school:department,major,required:amount(required),planID};
}
function semester(learn, schedule) {
  const term = clean(learn.text).match(/\d{4}-\d{4}[春秋夏]季学期课程/)?.[0]?.replace(/课程$/,'') || '';
  const listed = new Set();
  for (const [label] of learn.links) {
    const code = clean(label).match(/[（(]([A-Za-z0-9]{8,12})-\d+[）)]$/)?.[1];
    if (code) listed.add(code);
  }
  const scheduled = new Set();
  for (const [,url] of schedule.links) {
    const code = url.match(/;([a-zA-Z0-9]{8,12})(?:&|$)/)?.[1];
    if (code) scheduled.add(code);
  }
  for (const r of schedule.rows) if (r.length === 3 && /^\d{8}$/.test(clean(r[0]))) scheduled.add(clean(r[0]));
  // Prefer the registrar's timetable if Learn also displays next term.
  return {term, current:[...(scheduled.size ? scheduled : listed)],
    mismatch:!term || !scheduled.size || !listed.size || [...scheduled].some(c=>!listed.has(c)) || [...listed].some(c=>!scheduled.has(c))};
}

// Called in an isolated world. No page HTML, scripts, cookies, form values or
// student identifiers are forwarded to the workspace.
function readPage() {
  const text = document.body?.innerText || '';
  const rows = Array.from(document.querySelectorAll('tr')).filter(t=>!t.querySelector('table') && t.getBoundingClientRect().height)
    .map(t=>Array.from(t.cells,c=>c.innerText.trim()));
  const links = Array.from(document.links).filter(a=>a.getBoundingClientRect().height)
    .map(a=>[a.innerText.trim(),a.href]);
  return {text,rows,links};
}
const pause = ms => new Promise(resolve=>setTimeout(resolve,ms));
async function until(read, limit = 12000) {
  const end = Date.now()+limit;
  do {
    const value = await read();
    if (value) return value;
    await pause(250);
  } while (Date.now()<end);
  throw new Error('校内页面未就绪或登录已过期，请点击「登录教务」后重试。');
}
async function visit(web, url) {
  if (!campus(url)) throw new Error('校内地址无效。');
  let timer;
  try {
    await Promise.race([web.loadURL(url), new Promise((_,reject)=>{timer=setTimeout(()=>reject(new Error()),30000);})]);
  } catch {
    web.stop();
    throw new Error('无法连接教务页面，请检查校园网及登录状态。');
  } finally { clearTimeout(timer); }
}
async function inspect(web, reader, ...args) {
  if (!campus(web.getURL())) return null;
  const code = '('+reader.toString()+')(...'+JSON.stringify(args)+')';
  return web.executeJavaScriptInIsolatedWorld(310,[{code}]).catch(()=>null);
}
async function page(web, url, contains, limit, ready = () => true) {
  await visit(web,url);
  return until(async()=>{
    const p=await inspect(web,readPage);
    return p && clean(p.text).includes(contains) && ready(p) ? p : null;
  },limit);
}
function readCatalog() {
  const right = document.querySelector('iframe[name="right"]')?.contentDocument;
  const body = right?.querySelector('iframe[name="top"]')?.contentDocument?.body;
  if (!body || body.ownerDocument.readyState !== 'complete') return null;
  const rows = Array.from(body.querySelectorAll('tr')).filter(t=>!t.querySelector('table')).map(t=>Array.from(t.cells,c=>c.innerText.trim()));
  return rows.length>1 ? {rows,rule:right.body.innerText.replace(/\s/g,'').match(/修读要求[：:]([^。]{1,350}。)/)?.[1] || ''} : null;
}

// The university previews XLSX attachments in its paginated document viewer.
// Preserve row geometry; never concatenate adjacent rows into a replacement.
function previewPage(number, documentText) {
  const doc = document.querySelector('[data-page-number]') ? document :
    [...document.querySelectorAll('iframe')].map(f=>f.contentDocument).find(d=>d?.querySelector('[data-page-number]'));
  if (!doc) return null;
  const pages = [...doc.querySelectorAll('[data-page-number]')].filter(p=>p.getBoundingClientRect().width>300);
  const page = pages.find(p=>Number(p.dataset.pageNumber)===number);
  if (!page) return null;
  page.scrollIntoView({block:'center'});
  if (documentText) {
    const lines = page.innerText.split(/\n/).map(s=>s.replace(/\s+/g,'')).filter(Boolean);
    if (!lines.length) return null;
    const folio = [lines.at(-1),lines[0]].find(line=>/^[—-]?\d{1,3}[—-]?$/.test(line));
    return {text:lines.join(''),count:pages.length,printed:folio ? Number(folio.replace(/\D/g,'')) : 0};
  }
  const lines = new Map();
  for (const el of page.querySelectorAll('div,span')) {
    if (el.children.length || !el.innerText.trim()) continue;
    const {x,y}=el.getBoundingClientRect();
    const row=[...lines.keys()].find(v=>Math.abs(v-y)<2) ?? y;
    if (!lines.has(row)) lines.set(row,[]);
    lines.get(row).push([x,el.innerText.trim()]);
  }
  if (!lines.size) return null;
  return {count:pages.length,rows:[...lines.values()].map(r=>r.sort((a,b)=>a[0]-b[0]).map(c=>c[1]).join('').replace(/\s/g,''))};
}
function parseRelations(pages, skipped = []) {
  if (!pages[0]?.join('').includes('实际所修') || !pages[0].join('').includes('被替代课程')) throw new Error('替代表表头已变更。');
  const relations=[];
  pages.forEach((rows,i)=>{
    for (const line of rows) {
      const m=line.match(/^(\d{8})(.+?)(\d(?:\.\d+)?)(\d{8})(\D.*?)(\d(?:\.\d+)?)$/);
      if (m) relations.push({from:m[1],to:m[4],name:m[5],credits:Number(m[6]),page:i+1});
      else if (/\d{8}/.test(line)) skipped.push(i+1);
    }
  });
  return relations;
}
async function replacements(web, data) {
  const p=await page(web,routes.replacements,'课程替代关系');
  const files=p.links.filter(([name,url])=>/^课程替代关系.*\.xlsx$/i.test(clean(name))&&fileID(url));
  const version=s=>clean(s).match(/\d{8}/)?.[0] || '';
  const [name,url]=files.sort((a,b)=>version(b[0]).localeCompare(version(a[0])))[0] || [];
  if (!url) throw new Error('替代表附件不可用');
  data.relationID=fileID(url);
  data.relationDate=version(name);
  data.policyID=fileID(p.links.find(([s])=>s.includes('本科课程学分替代的管理办法'))?.[1]);
  await visit(web,info+'wj/openNewWindow?fileId='+data.relationID);
  const pages=[];
  let count=1;
  for (let i=1;i<=count;i++) {
    const pageData=await until(()=>inspect(web,previewPage,i,false),i===1?15000:4500);
    if (pageData.count>60 || (i>1 && count!==pageData.count)) throw new Error('替代表页数异常');
    count=pageData.count;
    pages.push(pageData.rows);
  }
  const skipped=[];
  data.relations=parseRelations(pages,skipped);
  if (skipped.length) data.missing.push('替代表第 '+[...new Set(skipped)].join('、')+' 页存在未能解析的行，请核实原件。');
}
// Printed folios and PDF preview numbers can differ because of front matter.
// Directory hits only suggest pages to read. Always verify the actual title.
function programmePages(pages, school, major, count) {
  const offsets=new Map();
  const starts=new Set();
  for (const [page,p] of pages) {
    const offset=page-p.printed;
    if (p.printed && offset>=0 && offset<=10) offsets.set(offset,1+(offsets.get(offset)||0));
    for (const name of [major,school]) {
      for (const suffix of p.text.split(clean(name)).slice(1)) {
        const m=suffix.match(/^(?:专业|本科|培养方案|教学计划|[.．·…⋯_—-])*(\d{1,3})(?!\d)/);
        if (m && Number(m[1])>0) starts.add(Number(m[1]));
      }
    }
  }
  const deltas=[...offsets].filter(([,n])=>n>=2).sort((a,b)=>b[1]-a[1]).map(([d])=>d);
  // Some previews omit the printed folio. Bound the search to the first few
  // pages around an actual directory entry; never scan an entire handbook.
  const candidates=new Set();
  for (const delta of new Set([...deltas,0,1,2,3,4,5,6,7,8])) {
    for (const start of starts) if (start+delta<=count) candidates.add(start+delta);
  }
  return [...candidates].slice(0,12);
}
function programmeExcerpt(text, school, major) {
  const title=text.slice(0,180);
  const pos=title.indexOf(clean(major));
  if (pos<0 || !/培养方案|培养目标|毕业要求/.test(title) || /目录|(?:[.．·…⋯]){3,}/.test(title)) return '';
  if (!title.includes(clean(school)) && (title.slice(0,pos).includes('学院') || !/^(专业)?(本科)?培养方案/.test(title.slice(pos+clean(major).length)))) return '';
  const marker=text.search(/毕业要求|毕业学分|最低学分|基本要求|课程设置|学分要求|学分构成|总学分/);
  if (marker<0 || !text.includes('学分')) return '';
  return text.slice(0,Math.min(marker,80))+(marker>80?'…':'')+text.slice(marker,marker+1100);
}
async function programme(web, data, pages, count) {
  for (const page of programmePages(pages,data.school,data.major,count)) {
    const p=pages.get(page) || await until(()=>inspect(web,previewPage,page,true),2000).catch(()=>null);
    const text=p && programmeExcerpt(p.text,data.school,data.major);
    if (text) {
      data.excerpts.push({source:'主修专业培养方案',page,text});
      return;
    }
  }
  data.missing.push('未从年级手册核实主修专业的学分条款，专业要求以个人方案和课组目录为准。');
}
// An attachment link alone provides no evidence of a rule. Keep only
// relevant excerpts and the actual preview page number.
async function excerpts(web, data, id, source, limit, pattern) {
  if (!id) throw new Error('无文件');
  await visit(web,info+'wj/openNewWindow?fileId='+id);
  const before=data.excerpts.length, pages=new Map();
  let count=0;
  for (let i=1;i<=limit;i++) {
    const p=await until(()=>inspect(web,previewPage,i,true),i===1?12000:2200).catch(()=>null);
    if (!p) continue;
    pages.set(i,p);
    count=p.count;
    limit=Math.min(p.count,limit);
    const selected=p.text.split(/(?<=[。！？])/u).filter(line=>pattern.test(line) && line.length<=550);
    if (selected.length) data.excerpts.push({source,page:i,text:selected.join('').slice(0,1400)});
  }
  const found=data.excerpts.length>before;
  if (source==='年级培养方案') await programme(web,data,pages,count);
  if (!found) throw new Error('未读取到条款');
}
const emptyPage = {text:'',links:[],rows:[]};
async function collect(web) {
  const missing=[];
  async function optional(name, read, fallback) {
    try { return await read(); } catch { missing.push(name+'未取得，相关结论需复核。'); return fallback; }
  }
  const learn=await optional('网络学堂',()=>page(web,routes.learn,'所学课程',9000,
    p=>p.links.some(([s])=>/-\d+[）)]$/.test(clean(s)))),emptyPage);
  const data=profile(await page(web,routes.profile,'修读类型'));
  data.missing=missing;
  data.excerpts=[];
  const plan=await page(web,routes.plan,'方案内实际完成总学分');
  const grades=await page(web,routes.grades,'已修课程成绩表');
  const id=clean(plan.text).match(/学号[：:](\d{8,12})/)?.[1];
  if (!id || !clean(grades.text).includes(id) || amount(clean(plan.text).match(/应完成总学分[：:]([\d.]+)/)?.[1])!==data.required)
    throw new Error('个人方案与成绩单不匹配，请重新登录。');
  data.recorded=amount(clean(plan.text).match(/方案内实际完成总学分[：:]([\d.]+)/)?.[1]);
  data.groups=completion(plan.rows);
  data.passed=transcript(grades.rows);
  const schedule=await optional('教务课表',()=>page(web,routes.schedule,'一级课表'),emptyPage);
  const term=semester(learn,schedule);
  if (term.mismatch) missing.push('网络学堂与教务课表未完全匹配，请逐项核实本学期课程。');
  data.term=term.term;
  data.current=term.current;
  await optional('主修课程目录',async()=>{
    await visit(web,school+'jhBks.vjhBksPyfakzbBs.do?m=pyfakzFrame&fajhh='+data.planID+'&theModule=pyfa');
    const detail=await until(()=>inspect(web,readCatalog),45000);
    data.catalog=catalogue(detail.rows); data.rule=detail.rule;
    for (const g of data.groups) {
      if (!g.met && !g.courses.length && !data.catalog[g.name]) missing.push('未在主修课程目录定位「'+g.name+'」，请核实该课组可选课。');
    }
  });
  await optional('年级培养方案',async()=>{
    const p=await page(web,routes.handbook,'培养方案.pdf');
    data.handbookID=fileID(p.links.find(([s])=>clean(s)===data.year+'级培养方案.pdf')?.[1]);
  });
  await optional('课程替代关系',()=>replacements(web,data));
  await optional('替代管理条款',()=>excerpts(web,data,data.policyID,'课程学分替代管理办法',4,/替代|重复计|办理/));
  await optional('年级方案通用条款',()=>excerpts(web,data,data.handbookID,'年级培养方案',10,/思政|限选课|通识选修|同时满足|重复计算|游泳|体质健康/));
  return data;
}

function graduationReader({BrowserWindow,session}) {
  let pending, login;
  const partition=session.fromPartition('persist:graduation');
  partition.setPermissionRequestHandler((_w,_p,cb)=>cb(false));
  partition.setPermissionCheckHandler(()=>false);
  partition.on('will-download',event=>event.preventDefault());
  partition.webRequest.onBeforeRequest((details,cb)=>cb({cancel:!campus(details.url) && !/^(data|blob|about):/.test(details.url)}));
  function create(visible) {
    const win=new BrowserWindow({show:visible,width:1280,height:850,autoHideMenuBar:true,
      webPreferences:{session:partition,nodeIntegration:false,sandbox:true,contextIsolation:true,webSecurity:true,backgroundThrottling:false}});
    win.webContents.setWindowOpenHandler(({url})=>{
      if (visible && campus(url)) setImmediate(()=>{if (!win.isDestroyed()) visit(win.webContents,url).catch(()=>{});});
      return {action:'deny'};
    });
    win.webContents.on('will-navigate',(event,url)=>{if(!campus(url))event.preventDefault();});
    return win;
  }
  return async action=>{
    if (action==='login' || action==='infoLogin') {
      if (pending) throw new Error('核对正在运行，请稍后再登录。');
      if (login && !login.isDestroyed()) login.show();
      else {
        login=create(true);
        login.on('closed',()=>{login=null;});
      }
      await visit(login.webContents,routes[action]);
      return;
    }
    if (action!=='collect') throw new Error('未知操作。');
    if (!pending) {
      const hidden=create(false);
      pending=collect(hidden.webContents).finally(()=>{
        if(!hidden.isDestroyed()) hidden.destroy();
        pending=null;
      });
    }
    return pending;
  };
}
module.exports={graduationReader,campus,fileID,profile,completion,transcript,catalogue,semester,parseRelations,programmePages,programmeExcerpt,collect,routes};
