# 功能需求追踪表
依据团队 2026-11-08 SRS 的 FR-001～085。实现入口与已有测试用于定位验收证据；未逐条专门断言的条目仍需人工复核，不将模块测试等同于每条需求均已通过。

| 编号 | 需求 | 实现入口 | 验证入口（模块级） |
| --- | --- | --- | --- |
| FR-001 | 系统应允许授权创建者填写名称、说明并建立唯一编号的任务草稿。 | main.go · task/create, task/update, task/activate | TestExtendedWorkflow |
| FR-002 | 系统应将任务绑定至一个明确的指南版本，任务启动后不得静默替换。 | main.go · task/create, task/update, task/activate | TestExtendedWorkflow |
| FR-003 | 系统应支持PDF、DOCX、TXT单文件导入，并逐项反馈可处理性。 | main.go · document/create, document/confirm, document/update; export.go · parseFile | TestExtendedWorkflow; TestFileParsers |
| FR-004 | 系统应允许批量导入，并返回每项成功/失败状态。 | main.go · document/create, document/confirm, document/update; export.go · parseFile | TestExtendedWorkflow; TestFileParsers |
| FR-005 | 系统应支持直接粘贴或人工录入标注文本。 | main.go · document/create, document/confirm, document/update; export.go · parseFile | TestExtendedWorkflow; TestFileParsers |
| FR-006 | 系统应为文书维护来源、案例类型、案号及自定义显示名称。 | main.go · document/create, document/confirm, document/update; export.go · parseFile | TestExtendedWorkflow; TestFileParsers |
| FR-007 | 系统应尝试定位并提取裁判理由文本，未识别时必须提示人工处理。 | main.go · document/create, document/confirm, document/update; export.go · parseFile | TestExtendedWorkflow; TestFileParsers |
| FR-008 | 系统应允许授权人员校正提取范围或工作文本，并重新计算字符索引。 | main.go · document/create, document/confirm, document/update; export.go · parseFile | TestExtendedWorkflow; TestFileParsers |
| FR-009 | 系统应支持进行中的任务追加文书，不破坏已有版本。 | main.go · document/create, state; web/app.js · tasks | TestExtendedWorkflow; 浏览器流程 |
| FR-010 | 系统应展示任务文书列表及各文书处理状态。 | main.go · document/create, state; web/app.js · tasks | TestExtendedWorkflow; 浏览器流程 |
| FR-011 | 系统应允许同一用户在同一任务内拥有多种角色。 | main.go · document/assign, document/assign-batch, user/create, user/update | TestExtendedWorkflow（部分角色与分配路径） |
| FR-012 | 系统应允许按文书、案例类型和人员批量建立分配记录。 | main.go · document/assign, document/assign-batch, user/create, user/update | TestExtendedWorkflow（部分角色与分配路径） |
| FR-013 | 系统应为同一文书的不同标注者建立互相隔离的工作版本。 | main.go · document/assign, document/assign-batch, user/create, user/update | TestExtendedWorkflow（部分角色与分配路径） |
| FR-014 | 系统应允许追加或停止人员分配，同时保留历史已提交成果。 | main.go · document/assign, document/assign-batch, user/create, user/update | TestExtendedWorkflow（部分角色与分配路径） |
| FR-015 | 系统应允许具备授权的管理者指派具有任务创建权限的人员。 | main.go · document/assign, document/assign-batch, user/create, user/update | TestExtendedWorkflow（部分角色与分配路径） |
| FR-016 | 系统应在任务启动前提供标签与关系定义的版本选择/配置入口。 | model.go · validateGuide, canReadGraph, canEdit; main.go · guide/create | TestExtendedWorkflow; TestWorkflow |
| FR-017 | 系统应在任务启动后锁定当期标签定义及代码。 | model.go · validateGuide, canReadGraph, canEdit; main.go · guide/create | TestExtendedWorkflow; TestWorkflow |
| FR-018 | 系统应在图版本及导出记录中引用实际使用的指南版本。 | model.go · validateGuide, canReadGraph, canEdit; main.go · guide/create | TestExtendedWorkflow; TestWorkflow |
| FR-019 | 系统应展示标签定义、关系语义和必要的标注提示。 | model.go · validateGuide, canReadGraph, canEdit; main.go · guide/create | TestExtendedWorkflow; TestWorkflow |
| FR-020 | 系统应按任务角色与对象归属校验读、写、裁定、导出权限。 | model.go · validateGuide, canReadGraph, canEdit; main.go · guide/create | TestExtendedWorkflow; TestWorkflow |
| FR-021 | 系统应向标注者提供“下一条”和个人待办列表。 | web/app.js · work, renderWork, spanDialog; model.go · validate | TestExtendedWorkflow; TestDomainRules; 浏览器流程 |
| FR-022 | 系统应显示完整裁判理由原文而非仅截断摘要。 | web/app.js · work, renderWork, spanDialog; model.go · validate | TestExtendedWorkflow; TestDomainRules; 浏览器流程 |
| FR-023 | 系统应记录每项标注相对于工作文本的字符区间[start,end)。 | web/app.js · work, renderWork, spanDialog; model.go · validate | TestExtendedWorkflow; TestDomainRules; 浏览器流程 |
| FR-024 | 系统应根据原文位置动态生成显示序号。 | web/app.js · work, renderWork, spanDialog; model.go · validate | TestExtendedWorkflow; TestDomainRules; 浏览器流程 |
| FR-025 | 系统应允许先圈定片段再补充命题类型，但提交前必须完整。 | web/app.js · work, renderWork, spanDialog; model.go · validate | TestExtendedWorkflow; TestDomainRules; 浏览器流程 |
| FR-026 | 系统应支持命题主类型SF、GF、SM、GM且限制非法值。 | web/app.js · work, renderWork, spanDialog; model.go · validate | TestExtendedWorkflow; TestDomainRules; 浏览器流程 |
| FR-027 | 系统应按新版口径支持GM-L/I/U/M/O及SM-C，不再将合同类放在GM-C。 | web/app.js · work, renderWork, spanDialog; model.go · validate | TestExtendedWorkflow; TestDomainRules; 浏览器流程 |
| FR-028 | 系统应支持六类非命题片段并与命题分开存储。 | web/app.js · work, renderWork, spanDialog; model.go · validate | TestExtendedWorkflow; TestDomainRules; 浏览器流程 |
| FR-029 | 系统应允许在草稿中调整标注范围、标签或删除重建片段。 | web/app.js · work, renderWork, spanDialog; model.go · validate | TestExtendedWorkflow; TestDomainRules; 浏览器流程 |
| FR-030 | 系统应在删除或重建片段后更新序号并检查关系引用完整性。 | web/app.js · work, renderWork, spanDialog; model.go · validate | TestExtendedWorkflow; TestDomainRules; 浏览器流程 |
| FR-031 | 系统应在命题列表中展示完整原文和类型信息。 | web/app.js · work, renderWork, spanDialog; model.go · validate | TestExtendedWorkflow; TestDomainRules; 浏览器流程 |
| FR-032 | 系统应隔离人员草稿和正式教学练习草稿。 | web/app.js · work, renderWork, spanDialog; model.go · validate | TestExtendedWorkflow; TestDomainRules; 浏览器流程 |
| FR-033 | 系统应支持个人标注草稿持久化和恢复。 | web/app.js · work, renderWork, spanDialog; model.go · validate | TestExtendedWorkflow; TestDomainRules; 浏览器流程 |
| FR-034 | 系统应支持源要素指向结论要素的支持关系S。 | model.go · validate; diagram.go; web/app.js · relationDialog, draw, components | TestDomainRules; 浏览器流程（部分关系类型） |
| FR-035 | 系统应支持反对关系A，其目标可为命题或可被攻击的关系。 | model.go · validate; diagram.go; web/app.js · relationDialog, draw, components | TestDomainRules; 浏览器流程（部分关系类型） |
| FR-036 | 系统应支持两个及以上成员的组合关系J。 | model.go · validate; diagram.go; web/app.js · relationDialog, draw, components | TestDomainRules; 浏览器流程（部分关系类型） |
| FR-037 | 系统应支持事实与一般规范之间的匹配关系M。 | model.go · validate; diagram.go; web/app.js · relationDialog, draw, components | TestDomainRules; 浏览器流程（部分关系类型） |
| FR-038 | 系统应支持两个及以上成员的同一关系I。 | model.go · validate; diagram.go; web/app.js · relationDialog, draw, components | TestDomainRules; 浏览器流程（部分关系类型） |
| FR-039 | 系统应允许标注者在图示区通过拖动/连接图元建立和修改关系。 | model.go · validate; diagram.go; web/app.js · relationDialog, draw, components | TestDomainRules; 浏览器流程（部分关系类型） |
| FR-040 | 系统应支持一份文书的多个互不连通论证子图。 | model.go · validate; diagram.go; web/app.js · relationDialog, draw, components | TestDomainRules; 浏览器流程（部分关系类型） |
| FR-041 | 系统应在标注变更后刷新相应的图示。 | model.go · validate; diagram.go; web/app.js · relationDialog, draw, components | TestDomainRules; 浏览器流程（部分关系类型） |
| FR-042 | 系统应允许图元拖拽改变布局且不改变论证关系语义。 | model.go · validate; diagram.go; web/app.js · relationDialog, draw, components | TestDomainRules; 浏览器流程（部分关系类型） |
| FR-043 | 图示节点应展示编号并可定位对应的完整命题原文。 | model.go · validate; diagram.go; web/app.js · relationDialog, draw, components | TestDomainRules; 浏览器流程（部分关系类型） |
| FR-044 | 系统应将关系视为可引用元素，允许嵌套、关系指向关系。 | model.go · validate; diagram.go; web/app.js · relationDialog, draw, components | TestDomainRules; 浏览器流程（部分关系类型） |
| FR-045 | 系统应拒绝自引用及会产生依赖环的关系结构。 | model.go · validate; diagram.go; web/app.js · relationDialog, draw, components | TestDomainRules; 浏览器流程（部分关系类型） |
| FR-046 | 系统应在删除元素时避免悬空参与项，并显式确认级联修改。 | model.go · validate; diagram.go; web/app.js · relationDialog, draw, components | TestDomainRules; 浏览器流程（部分关系类型） |
| FR-047 | 系统应支持按标注者独立提交一份文书的标注版本。 | main.go · graph/submit; store.go · graph revision CAS | TestWorkflow; TestExtendedWorkflow |
| FR-048 | 系统应记录提交人、时间和指南版本，已提交快照不得静默覆盖。 | main.go · graph/submit; store.go · graph revision CAS | TestWorkflow; TestExtendedWorkflow |
| FR-049 | 系统应在提交/发布前校验区间、标签、关系成员和参与者引用。 | main.go · graph/submit; store.go · graph revision CAS | TestWorkflow; TestExtendedWorkflow |
| FR-050 | 系统应向有权裁定者列出同一文书的全部已提交候选。 | main.go · graph/adopt, graph/submit, document/rework; web/app.js · compare, finalcompare | TestWorkflow; TestExtendedWorkflow; 浏览器流程 |
| FR-051 | 系统应提供各候选与原文的并排人工比对视图。 | main.go · graph/adopt, graph/submit, document/rework; web/app.js · compare, finalcompare | TestWorkflow; TestExtendedWorkflow; 浏览器流程 |
| FR-052 | 即使仅存在一个提交版本，系统也应允许进入裁定工作台。 | main.go · graph/adopt, graph/submit, document/rework; web/app.js · compare, finalcompare | TestWorkflow; TestExtendedWorkflow; 浏览器流程 |
| FR-053 | 系统应允许裁定者选用某候选项或重新标注并保存裁定草稿。 | main.go · graph/adopt, graph/submit, document/rework; web/app.js · compare, finalcompare | TestWorkflow; TestExtendedWorkflow; 浏览器流程 |
| FR-054 | 系统应允许裁定者对需专家讨论的争议项填写处理备注。 | main.go · graph/adopt, graph/submit, document/rework; web/app.js · compare, finalcompare | TestWorkflow; TestExtendedWorkflow; 浏览器流程 |
| FR-055 | 候选完全一致时系统应允许人工快速确认，不得无审核静默发布。 | main.go · graph/adopt, graph/submit, document/rework; web/app.js · compare, finalcompare | TestWorkflow; TestExtendedWorkflow; 浏览器流程 |
| FR-056 | 系统应在裁定者确认后生成唯一可标识的最终图版本。 | main.go · graph/adopt, graph/submit, document/rework; web/app.js · compare, finalcompare | TestWorkflow; TestExtendedWorkflow; 浏览器流程 |
| FR-057 | 已发布最终版应只读，所有编辑请求在服务端被拒绝。 | main.go · graph/adopt, graph/submit, document/rework; web/app.js · compare, finalcompare | TestWorkflow; TestExtendedWorkflow; 浏览器流程 |
| FR-058 | 系统应通过创建新任务/工作版本处理重标，而不覆盖已发布最终版。 | main.go · graph/adopt, graph/submit, document/rework; web/app.js · compare, finalcompare | TestWorkflow; TestExtendedWorkflow; 浏览器流程 |
| FR-059 | 标注者应可在最终版发布后只读对照其个人版本。 | main.go · graph/adopt, graph/submit, document/rework; web/app.js · compare, finalcompare | TestWorkflow; TestExtendedWorkflow; 浏览器流程 |
| FR-060 | 系统应支持输出包含源文本区间、类型、参与项和版本元信息的JSON。 | export.go; xlsx.go; diagram.go; jobs.go; main.go · import/bundle | TestWorkflow; TestExtendedWorkflow; 浏览器流程 |
| FR-061 | 系统应支持Excel导出并将命题、非命题、关系分表表示。 | export.go; xlsx.go; diagram.go; jobs.go; main.go · import/bundle | TestWorkflow; TestExtendedWorkflow; 浏览器流程 |
| FR-062 | 系统应允许按最终图版本导出PNG、JPG、SVG图示。 | export.go; xlsx.go; diagram.go; jobs.go; main.go · import/bundle | TestWorkflow; TestExtendedWorkflow; 浏览器流程 |
| FR-063 | 系统应支持输出文件自定义名称并过滤非法路径字符。 | export.go; xlsx.go; diagram.go; jobs.go; main.go · import/bundle | TestWorkflow; TestExtendedWorkflow; 浏览器流程 |
| FR-064 | 耗时导出应提供进度或明确执行状态。 | export.go; xlsx.go; diagram.go; jobs.go; main.go · import/bundle | TestWorkflow; TestExtendedWorkflow; 浏览器流程 |
| FR-065 | 系统应支持将同一任务的多文件结果打包下载。 | export.go; xlsx.go; diagram.go; jobs.go; main.go · import/bundle | TestWorkflow; TestExtendedWorkflow; 浏览器流程 |
| FR-066 | 系统应在二次权限校验后向用户提供最终成果下载。 | export.go; xlsx.go; diagram.go; jobs.go; main.go · import/bundle | TestWorkflow; TestExtendedWorkflow; 浏览器流程 |
| FR-067 | 系统应记录实际下载用户、时间和目标输出版本。 | export.go; xlsx.go; diagram.go; jobs.go; main.go · import/bundle | TestWorkflow; TestExtendedWorkflow; 浏览器流程 |
| FR-068 | 所有导出必须附带指南标识和文书/图版本标识。 | export.go; xlsx.go; diagram.go; jobs.go; main.go · import/bundle | TestWorkflow; TestExtendedWorkflow; 浏览器流程 |
| FR-069 | 系统应能校验再导入包的基本结构，并在新上下文中恢复数据。 | export.go; xlsx.go; diagram.go; jobs.go; main.go · import/bundle | TestWorkflow; TestExtendedWorkflow; 浏览器流程 |
| FR-070 | 系统应按权限检索历史最终版和相应导出记录。 | export.go; xlsx.go; diagram.go; jobs.go; main.go · import/bundle | TestWorkflow; TestExtendedWorkflow; 浏览器流程 |
| FR-071 | 系统应允许教师创建独立教学样例。 | main.go · practice/create, practice/settings, practice/evaluate, graph/practice-text; web/app.js · teaching | TestWorkflow; TestExtendedWorkflow |
| FR-072 | 系统应为教学样例保存标准片段、标签、关系和指南版本。 | main.go · practice/create, practice/settings, practice/evaluate, graph/practice-text; web/app.js · teaching | TestWorkflow; TestExtendedWorkflow |
| FR-073 | 系统应为每位学生提供独立的练习标注工作区。 | main.go · practice/create, practice/settings, practice/evaluate, graph/practice-text; web/app.js · teaching | TestWorkflow; TestExtendedWorkflow |
| FR-074 | 练习中对文本的临时修改必须只作用于学生练习副本。 | main.go · practice/create, practice/settings, practice/evaluate, graph/practice-text; web/app.js · teaching | TestWorkflow; TestExtendedWorkflow |
| FR-075 | 系统应允许教师将提交练习与指定标准版并排比较。 | main.go · practice/create, practice/settings, practice/evaluate, graph/practice-text; web/app.js · teaching | TestWorkflow; TestExtendedWorkflow |
| FR-076 | 系统应允许教师公开评语后学生查看复盘反馈。 | main.go · practice/create, practice/settings, practice/evaluate, graph/practice-text; web/app.js · teaching | TestWorkflow; TestExtendedWorkflow |
| FR-077 | 系统应允许教师设置练习可见范围和开放状态。 | main.go · practice/create, practice/settings, practice/evaluate, graph/practice-text; web/app.js · teaching | TestWorkflow; TestExtendedWorkflow |
| FR-078 | 教学版本与科研标注任务、最终库应保持逻辑隔离。 | main.go · practice/create, practice/settings, practice/evaluate, graph/practice-text; web/app.js · teaching | TestWorkflow; TestExtendedWorkflow |
| FR-079 | 对照视图应覆盖片段范围、标签、关系成员和关系方向。 | main.go · practice/create, practice/settings, practice/evaluate, graph/practice-text; web/app.js · teaching | TestWorkflow; TestExtendedWorkflow |
| FR-080 | 系统应为关键创建、授权、提交、裁定、发布、导出和下载行为留痕。 | main.go · audit, security, state; store.go; model.go · annotateProvenance; web/app.js · guidehelp | TestExtendedWorkflow; TestWorkflow |
| FR-081 | 系统应区分任务、文书、标注版、裁定版、最终版等对象标识。 | main.go · audit, security, state; store.go; model.go · annotateProvenance; web/app.js · guidehelp | TestExtendedWorkflow; TestWorkflow |
| FR-082 | 系统应提供命题和关系规则的上下文提示及术语说明。 | main.go · audit, security, state; store.go; model.go · annotateProvenance; web/app.js · guidehelp | TestExtendedWorkflow; TestWorkflow |
| FR-083 | 系统应在网络/服务失败时保留已确认保存的数据并返回可操作错误信息。 | main.go · audit, security, state; store.go; model.go · annotateProvenance; web/app.js · guidehelp | TestExtendedWorkflow; TestWorkflow |
| FR-084 | 系统应针对坏文件、非法关系和版本不兼容给出可定位的错误原因。 | main.go · audit, security, state; store.go; model.go · annotateProvenance; web/app.js · guidehelp | TestExtendedWorkflow; TestWorkflow |
| FR-085 | 最终版本应可追溯到文书、指南、候选提交和裁定主体。 | main.go · audit, security, state; store.go; model.go · annotateProvenance; web/app.js · guidehelp | TestExtendedWorkflow; TestWorkflow |
