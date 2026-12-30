'use strict';
const {routes} = require('../graduation.cjs');
const root = 'https://zhjw.cic.tsinghua.edu.cn/';
const info = 'https://info.tsinghua.edu.cn/f/wj/openNewWindow?fileId=';
const item = root+'jhBks.vjhBksPyfakzbBs.do?m=pyfakzFrame&fajhh=501&theModule=pyfa';
const head = '课程属性|课组名|课程号|课程名|学分|成绩|绩点|应修学分|完成学分|应修门数|完成门数|是否完成'.split('|');
const grades = '课程号|课序号|课程名|学分|学时|成绩|绩点|替代课程|课程属性|特殊课程标志|学年学期|考试时间'.split('|');
const table = rows => '<table>'+rows.map(r=>'<tr><td>'+r.join('</td><td>')+'</td></tr>').join('')+'</table>';
const link = (url,name) => '<a href="'+url+'">'+name+'</a>';
const preview = lines => '<div data-page-number="1" style="width:500px">'+lines.map(l=>'<div>'+l+'</div>').join('')+'</div>';
const docs = {
  [routes.learn]:'所学课程 2027-2028 秋季学期课程 '+link('#','乙课（71000002-0）'),
  [routes.profile]:'修读类型'+table([['2024','测试学院',link(item,'测试专业'),'主修','5','','','','','']]),
  [routes.plan]:'学号：9999999999 应完成总学分：5 方案内实际完成总学分：2 '+table([head,
    ['限选','基础','71000001','甲课','2','EX','',3,2,1,1,'否'],
    ['71000002','乙课',3,'选课',''],['方向','','','','','',2,0,1,0,'否']]),
  [routes.grades]:'已修课程成绩表 学号：9999999999 '+table([grades,
    ['71000001',0,'甲课',2,32,'EX','GPA_PRIVATE','','','','','']]),
  [routes.schedule]:'一级课表 '+link('?x=0;71000002','乙课'),
  [item]:'<iframe name="right" src="/right"></iframe>',
  [root+'right']:'修读要求：完成测试。<iframe name="top" src="/catalog"></iframe>',
  [root+'catalog']:table([['所属课组','课程属性','课程号','课程名','学分'],['方向','限选','72000001','甲课',2]]),
  [routes.handbook]:link(info+'H-1','2024级培养方案.pdf'),
  [routes.replacements]:link(info+'T-1','课程替代关系20270101.xlsx')+link(info+'P-1','本科课程学分替代的管理办法.pdf'),
  [info+'T-1']:preview(['实际所修 被替代课程','<span>71000001甲课2</span><span>72000001甲课2</span>']),
  [info+'H-1']:preview(['目录 测试学院……2','通识选修测试。'])+
    '<div data-page-number="2" style="width:500px">测试学院测试专业本科培养方案。毕业要求为5学分。</div>',
  [info+'P-1']:preview(['替代申请测试。'])
};
module.exports={head,grades,docs:Object.fromEntries(Object.entries(docs).map(([k,v])=>[new URL(k).href,'<!doctype html><meta charset="utf-8">'+v]))};
