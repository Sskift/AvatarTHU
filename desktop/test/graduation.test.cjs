'use strict';
const test = require('node:test');
const assert = require('node:assert/strict');
const reader = require('../graduation.cjs');
const {route} = require('../bridge.cjs');
const {head, grades} = require('./graduation-fixture.cjs');

test('graduation accepts a fixed action and validated campus links only', async () => {
  assert.equal(route(['--view','graduation']),'/#view=graduation');
  for (const url of Object.values(reader.routes)) assert.ok(reader.campus(url));
  for (const url of ['file:///tmp/a','http://info.tsinghua.edu.cn/','https://info.tsinghua.edu.cn.example.com/',
    'https://personal@info.tsinghua.edu.cn','https://nottsinghua.edu.cn','https://info.tsinghua.edu.cn:8443/']) assert.ok(!reader.campus(url));
  const file='https://info.tsinghua.edu.cn/f/wj/openNewWindow?fileId=';
  assert.equal(reader.fileID(file+'A_b-2&extra=ignored'),'A_b-2');
  assert.equal(reader.fileID(file+'%2Fa'),'');
  assert.equal(reader.fileID('https://example.org/?fileId=A_b-2'),'');
  const partition={setPermissionRequestHandler(){},setPermissionCheckHandler(){},on(){},webRequest:{onBeforeRequest(){}}};
  const created=[];
  const collect=reader.graduationReader({session:{fromPartition(name){assert.equal(name,'persist:graduation');return partition;}},
    BrowserWindow:class {
      constructor(options){
        created.push(this);
        this.options=options;
        this.webContents={on(){},setWindowOpenHandler(){},loadURL(){throw Error('sensitive URL');},stop(){}};
      }
      isDestroyed(){return !!this.closed;}
      destroy(){this.closed=true;}
    }});
  await assert.rejects(collect('https://example.org'),/未知操作/);
  assert.equal(created.length,0);
  await assert.rejects(collect('collect'),/无法连接教务页面/);
  assert.equal(created.length,1);
  assert.equal(created[0].options.show,false);
  assert.equal(created[0].options.webPreferences.sandbox,true);
  assert.ok(created[0].closed);
});

test('registrar table parsing respects rowspans, blank groups, EX and outside boundaries',()=>{
  const rows=[head,['必修','课组甲','71000001','测试','2','EX','',3,2,2,1,'否'],
    ['71000002','测试2',1,'选课',''],['课组乙','','','','','',0,0,1,0,'否'],
    ['课程号',0,0,0,0,0,0,0,0,0],['71000003','方案外课',5,'P','']];
  const groups=reader.completion(rows);
  assert.equal(groups.length,2);
  assert.equal(groups[0].courses[1].state,'selected');
  assert.equal(groups[0].courses[0].state,'exempt');
  assert.equal(groups[1].courses.length,0);
  assert.throws(()=>reader.completion([['new header']]),/表头/);
  assert.throws(()=>reader.completion([head,['a','b']]),/格式/);
  const body=['EX','P','A-','60','59','F','选课','W',''].map((v,i)=>['7100000'+i,0,'甲课',2,32,v,'hidden','','','','','']);
  const result=reader.transcript([grades,...body]);
  assert.deepEqual(result.map(c=>c.state),['exempt','passed','passed','passed']);
  assert.ok(!JSON.stringify(result).includes('hidden'));
  assert.throws(()=>reader.transcript([grades,body[0].slice(0,-1)]),/列数/);
});

test('main programme, timetable and course groups are resolved by ID',()=>{
  const page={rows:[['2025','测试学院','测试专业','主修','123'],['2025','测试学院','测试专业','辅修',50]],
    links:[['测试专业','https://zhjw.cic.tsinghua.edu.cn/jhBks.vjhBksPyfakzbBs.do?fajhh=1234']]};
  assert.equal(reader.profile(page).planID,'1234');
  page.rows.push(page.rows[0]);
  assert.throws(()=>reader.profile(page),/唯一/);
  const catalog=reader.catalogue([['所属课组','课程属性','课程号','课程名','学分'],['基础','限选','71000001','测试课','2'],['PK000012','乙课','3']]);
  assert.deepEqual(catalog['基础'],['71000001','PK000012']);
  const term=reader.semester({text:'2027-2028 秋季学期课程',links:[['甲课(71000001-01)'],['其他学期（71000009-0）']]},
    {links:[['甲课','?id=0;71000001']],rows:[['71000002','0','跨学期训练']]});
  assert.deepEqual(term,{term:'2027-2028秋季学期',current:['71000001','71000002'],mismatch:true});
});

test('substitution evidence is directional, keeps page numbers and never joins separate rows',()=>{
  const skipped=[];
  const r=reader.parseRelations([['实际所修','被替代课程'],['71000001甲课2','71000002乙课2','71000003丙课1.571000004丁课2']],skipped);
  assert.deepEqual(r,[{from:'71000003',to:'71000004',name:'丁课',credits:2,page:2}]);
  assert.deepEqual(skipped,[2,2]);
  assert.throws(()=>reader.parseRelations([['old']]),/表头/);
});

test('handbook uses printed offsets only to locate a candidate, then checks the major and actual rules',()=>{
  const pages=new Map([[1,{text:'目录测试学院……103其他学院……111'}],[6,{text:'课程说明',printed:1}],[7,{text:'说明',printed:2}]]);
  const hits=reader.programmePages(pages,'测试学院','测试专业',202);
  assert.equal(hits[0],108);
  assert.deepEqual(reader.programmePages(pages,'其他院系','另一专业',202),[]);
  const excerpt=text=>reader.programmeExcerpt(text,'测试学院','测试专业');
  assert.match(excerpt('测试学院测试专业本科培养方案。毕业要求为5学分。'),/5学分/);
  assert.equal(excerpt('目录测试学院测试专业本科培养方案……103毕业要求为5学分。'),'');
  assert.equal(excerpt('其他学院测试专业本科培养方案。毕业要求为5学分。'),'');
  assert.equal(excerpt('测试学院另一专业本科培养方案。毕业要求为5学分。'),'');
  assert.equal(excerpt('测试学院测试专业本科培养方案。培养目标。'),'');
});
