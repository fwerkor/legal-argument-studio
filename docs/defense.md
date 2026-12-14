---
marp: true
theme: default
paginate: true
size: 16:9
footer: 南京大学软件学院 · 软件工程二
style: |
  section {
    font-family: "Microsoft YaHei", "Noto Sans CJK SC", sans-serif;
    background: #f8fafc;
    color: #263342;
    padding: 42px 62px 44px;
    font-size: 27px;
    line-height: 1.45;
    justify-content: flex-start;
  }
  h1 { color: #263e5b; font-size: 42px; letter-spacing: -1px; margin: 0 0 16px; }
  h2 { color: #304967; font-size: 30px; margin: 8px 0 12px; }
  h3 { color: #526b84; font-size: 25px; }
  strong { color: #304967; }
  table { font-size: 25px; width: 100%; }
  th { background: #304967; color: white; }
  td, th { padding: 12px 15px; border-color: #d9e2ed; }
  footer, section::after { color: #778498; font-size: 15px; }
  section.lead { background: #263e5b; color: #f3f7fc; justify-content: center; padding: 78px 90px; }
  section.lead h1 { color: #fff; font-size: 64px; margin-bottom: 22px; line-height: 1.2; }
  section.lead h2, section.lead strong { color: #dce6f2; }
  section.lead footer { color: #c0d2e4; }
  section.shot h1, section.dual h1 { font-size: 39px; margin-bottom: 9px; }
  section.shot p, section.dual p { margin: 6px 0; }
  section.shot .shotline { color: #536981; font-size: 23px; margin: 0 0 12px; }
  section.shot p:has(img) { text-align: center; line-height: 0; margin: 0; }
  section.shot img { border: 1px solid #ccd7e3; border-radius: 7px; box-shadow: 0 6px 18px #263e5b12; max-height: 500px; object-fit: contain; }
  section.shot .under { color: #475d73; font-size: 20px; text-align: center; margin-top: 10px; }
  .two { display: grid; grid-template-columns: 1fr 1fr; gap: 22px; margin-top: 6px; }
  .two > div { background: white; border: 1px solid #d7e0ea; border-radius: 8px; padding: 14px 18px; display: flex; flex-direction: column; align-items: center; }
  .two h3 { margin: 0 0 6px; align-self: flex-start; font-size: 24px; }
  .two img { width: 100%; height: 388px; object-fit: contain; }
  .two .desc { font-size: 19px; color: #536981; margin-top: 10px; align-self: flex-start; }
  .steps { display: grid; grid-template-columns: repeat(5,1fr); gap: 13px; margin: 28px 0; }
  .steps > div { background: #fff; border: 1px solid #d7e0ea; border-top: 4px solid #426483; padding: 20px 14px; border-radius: 6px; font-size: 21px; min-height: 120px; }
  .steps b { display: block; color: #263e5b; font-size: 26px; margin: 5px 0; }
  .stepnum { color: #7890a8; font-size: 16px; letter-spacing: 1px; }
  .layers { display: grid; gap: 12px; margin-top: 20px; }
  .layer { display: grid; grid-template-columns: 190px 1fr; gap: 18px; background: #fff; border: 1px solid #d7e0ea; border-radius: 6px; padding: 14px 20px; font-size: 23px; }
  .layer b { color: #304967; }
  .callout { background: #e8eff6; padding: 14px 20px; border-radius: 6px; font-size: 23px; margin-top: 16px; }
  .metric { display: grid; grid-template-columns: 1fr 1fr 1fr; gap: 16px; margin: 16px 0 12px; }
  .metric > div { padding: 18px; background: #fff; border: 1px solid #d7e0ea; border-radius: 8px; font-size: 19px; }
  .metric strong { font-size: 46px; display: block; }
---
<!-- _class: lead -->
<!-- _paginate: false -->

# 法律论证标注<br>与教学支持系统

## 裁判理由的结构化标注、人工裁定与教学复盘

南京大学软件学院 · 软件工程二

曹宇航　张秉运　邓鸿瑞　刘祥

---

# 01 / 项目目标与业务流程

将裁判文书中的说理文本转化为结构化论证材料，支持研究人员协同标注与教师组织练习。

<div class="steps">
<div><span class="stepnum">01</span><b>任务准备</b>导入文书<br>确认文本<br>分配人员</div>
<div><span class="stepnum">02</span><b>独立标注</b>划选片段<br>标记类型<br>建立关系</div>
<div><span class="stepnum">03</span><b>人工裁定</b>比较候选<br>选用与修订<br>发布最终版</div>
<div><span class="stepnum">04</span><b>成果管理</b>导出归档<br>追踪来源<br>支持复用</div>
<div><span class="stepnum">05</span><b>教学支持</b>设置标准<br>独立练习<br>反馈复盘</div>
</div>

**核心原则：** 人工判断、版本可追溯、独立工作空间、科研与教学隔离。

---
<!-- _class: shot -->

# 02 / 系统总览

<div class="shotline">统一入口：任务、个人标注、人工裁定、成果、教学与规则管理。</div>

![width:920px](screens/01-overview.png)

<div class="under">首页展示当前账户可见的业务数据及核心流程入口。</div>

---
<!-- _class: shot -->

# 03 / 任务与文书管理

<div class="shotline">管理任务状态与指南版本，查看每份文书的分配和提交进度。</div>

![width:920px](screens/02-tasks.png)

<div class="under">支持按文书检索、批量分配、已发布成果追踪和独立重标。</div>

---
<!-- _class: dual -->

# 04 / 文书导入与人员分配

<div class="two">
<div><h3>文书导入</h3><img src="screens/03-import.png" /><div class="desc">支持 PDF、DOCX、TXT、批量文件及直接粘贴；维护来源与案例信息。</div></div>
<div><h3>任务分配</h3><img src="screens/04-assignment.png" /><div class="desc">确认裁判理由后分配标注者与裁定者；不同标注者拥有独立工作版本。</div></div>
</div>

---
<!-- _class: shot -->

# 05 / 核心工作台：三栏联动

<div class="shotline">裁判理由原文、标注列表与论证图示统一呈现，支持双向定位。</div>

![width:920px](screens/05-workspace.png)

<div class="under">可调整栏宽、缩放和平移、拖拽图元、切换独立子图；支持保存草稿。</div>

---
<!-- _class: dual -->

# 06 / 片段标注与关系构建

<div class="two">
<div><h3>划选文本，添加标注</h3><img src="screens/06-annotation.png" /><div class="desc">记录字符区间、主标签、次标签及备注；命题与非命题分别维护。</div></div>
<div><h3>连接图元，建立关系</h3><img src="screens/07-relation.png" /><div class="desc">支持 S / A / J / M / I 五类关系，关系节点也可参与合法的嵌套结构。</div></div>
</div>

---
<!-- _class: shot -->

# 07 / 人工裁定：候选并排比较

<div class="shotline">提交后的候选版本只读；裁定者逐项核对原文、标签和关系方向。</div>

![width:920px](screens/08-comparison.png)

<div class="under">支持采用全部候选或选择部分图元及关系依赖，也可重新标注。</div>

---
<!-- _class: shot -->

# 08 / 裁定工作台与最终版发布

<div class="shotline">候选复制到独立裁定稿，人工修订并填写处理备注后确认发布。</div>

![width:920px](screens/09-review.png)

<div class="under">个人提交 → 裁定草稿 → 最终版；原始候选保留，不被裁定稿覆盖。</div>

---
<!-- _class: shot -->

# 09 / 最终成果与版本保护

<div class="shotline">最终版只读，保留文书、指南、裁定人及候选来源。</div>

![width:920px](screens/10-final.png)

<div class="under">标注者可回看个人提交与最终版；重标通过独立的新任务完成。</div>

---
<!-- _class: shot -->

# 10 / 成果中心与结构化导出

<div class="shotline">持久化导出作业，支持进度反馈、下载记录、文件命名与批量归档。</div>

![width:920px](screens/11-exports.png)

<div class="under">JSON、Excel（3 张工作表）、PNG / JPG / SVG、工作文本及来源清单。</div>

---
<!-- _class: shot -->

# 11 / 版本化标注指南

<div class="shotline">统一展示命题类型、非命题分类、关系语义与规则说明。</div>

![width:920px](screens/12-guide.png)

<div class="under">任务启动后冻结指南；新增指南版本不改变既有成果的解释。</div>

---
<!-- _class: shot -->

# 12 / 教学空间与独立练习

<div class="shotline">教师创建标准答案、设置开放状态与可见学生，学生独立作答。</div>

![width:920px](screens/16-practice.png)

<div class="under">复用标注交互；练习文本、学生草稿与科研成果分别管理。</div>

---
<!-- _class: shot -->

# 13 / 教师评价与学生复盘

<div class="shotline">教师将学生提交与标准答案并排核对，填写评语并控制公开范围。</div>

![width:920px](screens/17-feedback.png)

<div class="under">保留原文、片段区间、标签及关系以支持人工评价，不自动替代教师评分。</div>

---
<!-- _class: shot -->

# 14 / 多角色权限与协作

<div class="shotline">管理员、任务创建者、标注者、裁定者、教师和学生共六类角色。</div>

![width:920px](screens/13-roles.png)

<div class="under">同一账户可拥有多种角色；服务端按角色及具体任务、文书、图版本校验授权。</div>

---
<!-- _class: shot -->

# 15 / 审计与可追溯性

<div class="shotline">记录登录、任务创建、分配、保存、裁定、发布、导出及下载等关键行为。</div>

![width:920px](screens/14-audit.png)

<div class="under">审计记录可按内容检索，定位主体、操作时间、执行结果和资源标识。</div>

---

# 16 / 技术栈选择

| 层次 | 技术 | 选择依据 |
| --- | --- | --- |
| 前端 | HTML / CSS / JavaScript / SVG | 原生浏览器能力足以实现三栏联动、文本选区与交互式论证图；减少构建与运行依赖 |
| 后端 | Go 1.25 · net/http | 静态编译、跨平台交付；标准库适合 HTTP 服务、文件处理和并发导出 |
| 数据库 | SQLite / MySQL / PostgreSQL | SQLite 便于本地验收；另外两种适用于独立数据库服务；统一关系模型与事务规则 |
| 部署与工程 | Go Modules / Docker Compose / GitHub Actions | 锁定依赖、自动初始化、可选容器部署和多数据库回归测试 |

<div class="callout">默认使用 SQLite，启动时自动建表；无需 Node.js 或单独的数据库服务即可运行系统。</div>

---

# 17 / 总体架构与关键设计

<div class="layers">
<div class="layer"><b>浏览器表示层</b><span>文书与任务管理 · 标注工作台 · 人工裁定 · 教学 · 成果中心</span></div>
<div class="layer"><b>HTTP 应用层</b><span>会话与权限校验 · 业务工作流 · 导出作业接口</span></div>
<div class="layer"><b>领域模型</b><span>稳定图元 ID · 关系参与项 · 字符区间 · 指南版本 · 图版本校验</span></div>
<div class="layer"><b>基础设施</b><span>统一 SQL 适配层（SQLite / MySQL / PostgreSQL）· 持久化导出队列 · 备份恢复</span></div>
</div>

<div class="callout">模块化单体便于课程交付。事务维护数据一致性，修订号避免过期写入；导出执行器可独立运行。</div>

---

# 18 / 验证与交付

<div class="metric">
<div><strong>3</strong>实际数据库工作流通过<br>SQLite / MySQL / PostgreSQL</div>
<div><strong>20 / 20</strong>并发保存请求成功<br>100 个预置会话</div>
<div><strong>474 ms</strong>本地服务端保存 P95<br>5,580 字符文书</div>
</div>

- 自动化测试覆盖领域校验、权限隔离、版本冻结、导出再导入及备份恢复。
- Chromium 实际走查核心业务路径；GitHub Actions 配置数据库与浏览器回归。
- 采用源码及配置文件交付，提供可复现的部署方式和需求追踪表。

<small>并发数字为一次 SQLite 本地基准测试，不含浏览器及网络延迟；真实中文 PDF 和复杂长文书仍需最终领域验收。</small>

---
<!-- _class: lead -->
<!-- _paginate: false -->

# 感谢聆听

## 法律论证标注与教学支持系统

南京大学软件学院 · 软件工程二
