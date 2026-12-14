# Harness 网关接口交付包

**版本**：V2.0（2026-12-10 修订）\
**测试 Base URL**：`https://testapi.soloai.chat`\
**对应网关版本**：`harness-api-20261210-ba8c76b`（2026-12-10 生产；commit `ba8c76bd6`，镜像构建 `48582641878`、打包 `48582641420` 通过；能力注册表 77 行，含 `max_reference_audios` / `supports_auto_duration`；A3 真实 JWT 待复测）\
**A3 目录版本**：2026-11-27 实测 `catalog_version=v12`；2026-11-30 金丝雀新增 2 个 480P 逻辑 ID（video 口径 51）；2026-12-03 隔离 C03 暂停型号后 video 口径 50、Plan 16、总数 106；2026-12-10 能力注册表 77 行（video 50 / plan 17 / image 10），`reference_video_billing`、9 个 `input_modes` 与图片合同名已校准；实际 `catalog_version` 与 HTTP 目录以 Harness 真实 JWT 复测为准\
**B4 接口版本**：`interface_version=v2`（与本文档 V2.0 不是同一版本号）\
**本次主交付**：[联调反馈差异与处理指引 V1.0（DOCX）](./releases/Harness_联调反馈差异与处理指引_V1.0_2026-11-23.docx) —— 只讲差异、处理动作和复测标准；完整手册为参考\
**2026-12-10 能力交付物**：[模型能力清单 V2（XLSX）](./releases/Harness_模型能力清单_20261210_V2.xlsx) / [模型能力与视频验收 V2（DOCX）](./releases/Harness_模型能力与视频验收_20261210_V2.docx) —— 当前能力交付物，2026-11-23 版本转为历史\
**2026-11-27 增量**：[V2.3 复测问题修复与证据报告](./15-v23-retest-remediation-20261127.md) —— TVC 8 次请求的预扣/退款凭证、22+7 停用清单、P0 修复范围\
**2026-12-10 增量**：媒体能力注册表扁平化（9 个 `input_modes`、`reference_video_billing`、帧支持由输入模式派生）；图片合同名校准为 Nano Banana `gemini_image_v1` / GPT Image `openai_image_v1`；生产库 77 行（video 50 / plan 17 / image 10）；CI 与镜像构建通过。线上 A3 真实 JWT 未复测；能力表单类型切换残留缺陷待修；HappyHorse/Grok 待上游确认\
**2026-12-10 补充**：A3 向后兼容地新增 `max_reference_audios`（0 表示不接受参考音频）与 `supports_auto_duration`（仅供应商接受 `seconds=-1` 时为 true，区别于 `aspect_ratios: adaptive`）两个可选字段；管理页收敛为纯供应商规格编辑器，日常表单只维护模型规格，验证记录、证据 ID、计费元数据、请求合同模板/JSON、内部供应商与成本字段隐藏但仍存储且保存时原样保留；该页只维护供应商规格，A3 自动同步；V2 XLSX/DOCX 生成于这两个字段之前，待代码验证后重新生成\
**2026-12-10 列表精简**：能力列表移除验证列与验证状态筛选，资源池与类型合并为单一英文列，表头下拉可直接切换 `all` / `video` / `image` / `plan`（实测 77 / 10 / 17）；生产已部署 `ba8c76b` 并回填 77 行新字段（48 行参考音频上限大于 0，6 行自动时长）\
**首次交付日期**：2026-10-25

> **2026-12-14 上游变更与对齐**
>
> 供应商 2026-12-13 周末运维后：可分配分组改为 19 个（A 号池 / S 直连），视频模型改为展示名（`Seedance 2.0 720P`、`Wan 3.0 480P` 等），上游任务插件升级 `sora@1.1.13`，视频请求契约变为 **`seconds`≥5 且不接受 `aspect_ratio`/`size`/`resolution`**。
>
> 我方已完成：15 个上游令牌改到新分组；21 个生产渠道 `group`+`models` 对齐（旧 API ID 作为别名保留）；补回 12 个视频渠道的 `task_extend_plugin_keys=["supplyvideo"]`；`GroupRatio`/`pricing_group_order`/`UserUsableGroups` 对齐 19 组；`supplyvideo` 插件升级 1.5.3，支持全部 35 个上游展示名并按新契约（5 秒下限、拒绝 `aspect_ratio`）校验。
>
> **2026-12-14 全量实测（124 项真实付费调用）**：图片 **10/10 通过**；文本 **56/66 通过**（其余为上游型号不可用或瞬时限流）；视频 **18 个 completed、1 个上游失败、17 个上游任务卡死 70+ 分钟**（任务 ID 清单见 3.5.3），另有 12 个提交失败中 10 个为测试参数问题、2 个为本地逻辑 ID 被同步清理。同步状态 `success`，0 错误。

> **当前线上版本**：`harness-api-20261214-aa9adb7`（commit `aa9adb741`）——含 403 配置修复、35 个展示名能力行、逻辑 ID 下线、PAI Wan `aspect_ratio` 明确拒绝，以及展示名计费判定与 Kling 参考视频修正。

> **2026-12-14 403 热修与复核（追加）**
>
> Harness 163 型号纯 HTTP 实测全部 403，根因是我方分组对齐时删除了内部令牌仍在使用的旧组（`TA-seedance分组` 及 `default`/`vip`），属**我方配置回归**。已修复：16 种旧组令牌 1:1 迁移到新组、`UserUsableGroups`/`GroupRatio` 补回 `default`/`vip`/`svip`/`admin`；token 5 与 default 令牌请求 `/v1/models` 已恢复 200。
>
> 同步完成：35 个展示名能力行补齐、`seed` 110 行与生产一致、两个逻辑 ID 已从渠道/能力表/seed 下线。9:16 受控实测（ffprobe 核验成片）：Kling/HappyHorse/Grok 输出 720×1280/704×1280 竖屏；**PAI Wan 展示名（`Wan 3.0 *`）与 Seedance 不接受 `aspect_ratio`（PAI Wan 默认 854×480 横屏），但 TA Wan API ID（`wan3.0-video-*`）支持 9:16，成片 480×854**。35 笔历史任务按 `harness_request_id` 可查到 35 条 B1 事件，B3 合计 9,140,000 quota = 18.28 USD，未发现重复扣费。
>
> 详见 [A3 文档 3.5 / 3.6 节](./A3-model-catalog-update.md#36-2026-12-14-403-回归热修能力行补齐与-916-实测)。163 项复测需 Harness 用自己的 JWT 执行，我方无法代签。

---

## 一、文件清单

| # | 文件 | 用途 | 阅读顺序 |
| --- | --- | --- | --- |
| 13 | [联调反馈差异与处理指引](./13-feedback-diff-and-action-guide-20261123.md) | 8 项反馈的差异、Harness/网关动作、联合复测与验收标准 | **本次主交付** |
| 14 | [目录对齐与本地复测报告](./14-alignment-smoke-test-20261125.md) | 2026-11-25 渠道目录对齐、A3 新数量、7 个视频任务与图片实测结果 | **本次增量更新** |
| 15 | [V2.3 复测问题修复与证据报告](./15-v23-retest-remediation-20261127.md) | TVC 8 次请求预扣/退款凭证、22+7 停用清单、P0 修复与验收边界 | **当前口径优先看** |
| 16 | [P1-0 媒体计量只读审计](./16-p1-media-billing-audit-20261128.md) | 76 个 media 池条目的模型能力、计费事实、B1/B3 缺口与 A/B/C/D/E 矩阵 | **P1 范围确认前必读** |
| 01 | [接入指南](./01-integration-guide.md) | Base URL、接口清单、请求头、资源池、分页、错误体与调用示例 | 完整参考 |
| 11 | [联调反馈处理说明](./11-feedback-resolution-20261123.md) | 2026-11-21 反馈的逐项结论、当前环境、已知限制与后续待办 | **当前口径优先看** |
| 12 | [可复测模型清单](./12-retest-model-list-20261123.md) | A3 目录声明与初步核实可调模型的区别、分池模型清单与复测要求 | **模型联调前必读** |
| A3 | [模型列表结构更新](./A3-model-catalog-update.md) | A3 响应结构与展示方式；当前可调集合以第 12 号文档为准 | 目录结构参考 |
| 08 | [视频调用样例](./08-video-api-examples.md) | 视频池 / plan 池请求差异、任务轮询与内容下载示例 | 视频联调前读 |
| 09 | [图片调用样例](./09-image-api-examples.md) | GPT Image 同步 / Nano Banana Gemini 同步调用示例 | 图片联调前读 |
| 10 | [全模型验收报告](./10-full-model-acceptance-20261117.md) | 2026-11-17 历史验收结果与上游阻塞清单 | 历史验收参考 |
| 02 | [鉴权配置](./02-auth-setup.md) | JWKS / iss / aud / sub 配置与 JWT 校验规则 | 第 2 篇 |
| 03 | [数据契约](./03-data-contract.md) | B1/B3 字段语义、事件类型、版本链、金额与单位字段限制 | 第 3 篇 |
| 04 | [联调验收清单](./04-acceptance-checklist.md) | 测试用例与预期响应；需结合第 11、12 号文档校准 | 第 4 篇 |
| 05 | [待确认事项](./05-pending-confirmations.md) | 历史契约差异记录；当前结论以第 11 号文档和 03 数据契约为准 | 历史参考 |
| 06 | [对外测试摘要](./06-test-summary.md) | 各接口历史测试状态 | 参考 |
| 07 | [验收证据](./07-acceptance-evidence.md) | 历史 JWT、图片、用量来源与金额核对记录 | 参考 |

### 1.1 交付文件（主交付 + 参考）

**本次主交付：**

- [Harness 联调反馈差异与处理指引 V1.0（DOCX）](./releases/Harness_联调反馈差异与处理指引_V1.0_2026-11-23.docx)
- [Harness 联调反馈差异与处理指引 V1.0（PDF）](./releases/Harness_联调反馈差异与处理指引_V1.0_2026-11-23.pdf)

**2026-12-10 能力交付物（当前）：**

- [Harness 模型能力清单 V2（XLSX）](./releases/Harness_模型能力清单_20261210_V2.xlsx)
- [Harness 模型能力与视频验收 V2（DOCX）](./releases/Harness_模型能力与视频验收_20261210_V2.docx)

**完整参考手册（按需查阅，不要求本次逐页重读）：**

- [Harness 最终模型接口联调手册 V1.2（DOCX）](./releases/Harness_最终模型接口联调手册_V1.2_2026-11-23.docx)
- [Harness 最终模型接口联调手册 V1.2（PDF）](./releases/Harness_最终模型接口联调手册_V1.2_2026-11-23.pdf)

> **注意**：`releases/` 下 2026-11-23 的 DOCX/PDF 为历史快照，尚未重新渲染；2026-11-25 的目录对齐与实测结果以第 14 号 Markdown 为准，2026-12-10 的能力交付物以上述 V2 XLSX/DOCX 为准。

---

## 二、建议阅读顺序

**给 Harness 后端开发：**

1. 先读 **13 联调反馈差异与处理指引** —— 只处理 8 项差异、动作和复测标准
2. 需要模型范围时再看 **12 可复测模型清单** —— 不要仅凭 A3 条目选择付费模型
3. 需要完整接口细节时查阅 **01 接入指南** —— Base URL、请求头、资源池和错误体
4. 阅读 **03 数据契约** —— 理解 B1/B3、分页、批查和金额口径
5. 联调时对照 **04 验收清单**，并结合 11/12/13 的修订逐项验证

**给 Harness 技术负责人：**

1. 先读 **13** —— 只了解 8 项差异、双方动作和验收标准
2. 需要模型范围时再看 **12** —— 确认当前可复测范围与已下架模型
3. 最后按需查看 **02 鉴权配置** 和 **06 测试摘要**，确认配置与验证边界

---

## 三、当前状态

### 3.1 当前环境

| 项 | 当前值 |
| --- | --- |
| HTTPS Base URL | `https://testapi.soloai.chat` |
| 网关版本 | `harness-api-20261210-962ad11`（2026-12-10 生产；commit `962ad1140`，CI `48496184260`、镜像构建 `48496142997`；GW 整改已包含；能力注册表 77 行；DeepSeek/GPT-6.2 真实请求已通过；A3 与真实 B1/B3 待 Harness JWT 复测） |
| A3 | `GET /v1/models`；2026-11-27 实测 `catalog_version=v12`（chat 30 / video 49 / image 10 / plan 17）；2026-11-30 后 video 口径 51；2026-12-02/03 隔离后生产 Ability 口径 video 50 / plan 16 / 总数 106；2026-12-10 能力注册表 77 行（video 50 / plan 17 / image 10），`reference_video_billing`、9 个 `input_modes` 与图片合同名已校准，生产库与 A3 投影规则已核对；线上 A3 HTTP/ETag/304 未用 Harness JWT 复测，实际 `catalog_version` 以复测为准 |
| B4 | `GET /internal/v1/gateway/health`，`interface_version=v2` |
| Harness 内网访问 | 同 VPC 内当前域名解析到 `10.245.222.6`，HTTPS 443 正常 |
| 公网访问 | 受当前 DNS / 入口配置影响；公网复测前需由运维确认解析与安全组 |
| 健康检查 | `GET /api/status` 返回 200 |
| 当前反馈结论 | [11-feedback-resolution-20261123.md](./11-feedback-resolution-20261123.md) |
| 当前可复测清单 | [12-retest-model-list-20261123.md](./12-retest-model-list-20261123.md) |
| 2026-11-25 复测结果 | [14-alignment-smoke-test-20261125.md](./14-alignment-smoke-test-20261125.md) |

> 本文档不包含上游供应 Key、Harness JWT、证书私钥或内部转接组件凭据。

### 3.2 目录声明与实测可调

A3 返回的是资源池和渠道声明的真实模型 ID。2026-11-25 已将 21 个渠道的 `models` 与上游 `/v1/models` 对齐；2026-11-26 上游同步后 chat 为 30；2026-11-30 480P 金丝雀新增两个逻辑 ID；2026-12-03 隔离 C03 暂停型号后 video 当前口径为 50、Plan 16。跨池重复仍然合法。

| 池 | 2026-11-23 A3（历史） | 2026-11-30 生产口径 | 当前说明 |
| --- | ---: | ---: | --- |
| `chat` | 26 | **30** | Harness 11-21 实测 26/26；11-26 上游同步后为 30，详见第 12 号文档 |
| `image` | 10 | 10 | GPT Image 4/4（`openai_image_v1`）；Nano Banana 4/6（`gemini_image_v1`），MIME 归一化已补，待 Harness 按字节复测 |
| `video` | 83 | **50** | 原 49 个精确 ID + 2 个 480P 逻辑 ID；2026-12-03 隔离 C03 暂停的 `seedance2.5-flash-720p-second-2` 后为 50；A3 HTTP 待 Harness JWT 确认 |
| `plan` | 80 | **16** | 渠道声明已与上游对齐；TA token 22 档已移除；2026-12-02 已移除停用的 `seedance2-fast-720p-once-1`，A3 HTTP 待 Harness JWT 确认 |
| `audio` | 0 | 0 | 预留池，本期不可调用 |

- `chat` 为默认池；`image`、`video`、`plan` 调用必须显式传对应的 `X-Route-Group`。
- 资源池只限制可选渠道集合，不会重写模型 ID；同一模型可以合法出现在多个池。
- A3 的 `capabilities` 是池级端点类型汇总，可能包含 `chat` / `stream` / `tools` 等通用标签，不能据此判断图片或视频的真实能力。
- 目录已对齐，但第 12 号文档仍是本轮复测清单；该清单是现场快照，不是永久合同清单。
- 2026-11-25 已按 7 个上游分组各抽测 1 个视频模型，7 个任务最终均 SUCCESS；不代表 49/17 个模型已全量完成生成验收，详见第 14 号文档。
- 2026-11-30 P1-A2 媒体账本已按 subject `harness-gateway` + 模型 `Nano Banana 2.1 1K` / `seedance2-480p-second-1` / `seedance2.5-flash-480p-once-2` 受控开启；只影响新请求，实际 B1/B3 字段待 Harness 新请求复测。
- 2026-12-01 P0-2 视频错误契约与 TA 终态用量传播已部署到 `558fb59`：Harness 400/5xx 错误补齐稳定 code、`request_id`、`retryable=false`，普通 API Key 保持旧结构；TA 终态 total tokens 通过 settlement/B1 usage correction 传播，B3 金额不变。PR #3 已合并，真实 Harness JWT 复测待执行。
- 2026-12-03 供应增量维护已部署到 `f0930f8`：两款 Flash once-2 限制参考视频；C03 暂停型号 `seedance2.5-flash-720p-second-2` 已隔离并验证不回弹；生产 Video 口径 50、Plan 16、总数预计 106。参考秒真实测试确认网关按 10 秒结算、供应商按 11 秒计费，少计约 USD 0.07；修复方案待确认。
- 2026-12-10 能力注册表共 77 行（video 50 / plan 17 / image 10）；`reference_video_billing` 为扁平枚举（none / additive_ceil / separate_reference_price / conditional_io / unknown），`input_modes` 为 9 值闭集。注册表行数属于能力元数据口径，不等同于当前可路由数量。
- 图片合同名以 A3 `model_capabilities.<模型>.request_contract.name` 为准：Nano Banana 6 行 `gemini_image_v1`，GPT Image 4 行 `openai_image_v1`；端点与价格未变。

### 3.3 已通过或已确认

| 项 | 状态 |
| --- | --- |
| RS256 JWT / JWKS 与 scope 隔离 | 已通过 |
| A3 200、ETag 304、无 JWT 401、错误 scope 403 | 历史通过；2026-11-30 新增两个逻辑 ID 后的 51 模型目录仍需 Harness 真实 JWT 复测 |
| 文字模型 | Harness 11-21 实测 26/26；11-23 有 3 条上游失败记录，详见 12 |
| GPT Image | 4/4（历史）；2026-11-25 抽测 `gpt-image-2.6-flare` 遇供应商侧 524 |
| Nano Banana | 4/6（历史）；2026-11-25 公网 1K 44.7s、4K 109.5s 均 200；MIME 归一化已补，待 Harness 按字节复测 |
| 视频抽样 | 2026-11-25 按 7 个上游分组各 1 个模型实测，最终均 SUCCESS；`wan3-720p-once` 耗时 17m46s |
| 480P 逻辑 ID 金丝雀 | 2026-11-30 两笔真实付费任务均 SUCCESS；正常 ID 结算 USD 0.32、`-noref` 结算 USD 0.28；产物均为可下载 MP4；`-noref` 带 `reference_video` 返回 400 且不建任务 |
| A3 旧 720P 清理 | 2026-12-02 已从渠道 69 移除停用型号并删除 Ability、写入同步忽略名单；2026-12-03 又隔离 C03 暂停的 `seedance2.5-flash-720p-second-2`；同步后未回弹，Video 口径 50、Plan 16；A3 HTTP/ETag/304 待 Harness JWT 复测 |
| B1 / B3 | 列表、分页、24 小时窗口、批查、权限隔离和 B4 字段已核对 |
| 请求 ID 关联 | Request ID 与 B1/B3 关联已确认 |
| 能力注册表与合同名 | 2026-12-10 按生产库核对 77 行（video 50 / plan 17 / image 10）；`reference_video_billing`、9 个 `input_modes`、帧支持派生规则已核对；Nano Banana 6 行 `gemini_image_v1`、GPT Image 4 行 `openai_image_v1`；线上 A3 HTTP/ETag 待 Harness JWT |

### 3.4 已知限制与后续待办

| 事项 | 责任方 | 当前口径 / 完成标准 |
| --- | --- | --- |
| 渠道 `models` 按上游真实供货校正 | 网关运维 | **已完成（2026-11-25）**：21 个渠道 extra=0；2026-11-30 金丝雀后 video 口径 51；2026-12-02 Plan 16（停用 720P 隔离）；2026-12-03 C03 暂停 Flash 720P 隔离，video 50 |
| A3 新目录真实验收 | 网关 + Harness | 待 Harness 用真实 JWT 实测：video 50、两个逻辑 ID、`catalog_version` 与 ETag/304 |
| 480P 正向参考视频付费调用 | Harness | 已验证正常 ID 与 `-noref` 的提交/产物/结算，以及 `-noref` 拒绝参考视频；正向带 `reference_video` 的付费生成建议由 Harness 用业务素材复测 |
| OpenResty / 图片长请求超时 | 网关运维 | **已完成（2026-11-25）**：testapi/papi 代理超时 600 秒；4K 公网 109.5s 返回 200 |
| 图片 / 视频 MIME 归一 | 网关研发 | **P0 已修复**：视频 GET / HEAD / Range 与 Gemini 图片按实际字节归一化；Harness 复测确认响应 MIME 与文件头一致 |
| B1 / B3 媒体单位字段 | 网关研发 + Harness | `usage_unit` / `billing_basis` 能表达 `second` / `per_call` / `image`，或双方确认保留 `token` 限制 |
| 参考秒计费 | 网关研发 + 供应商 | **已用真实任务确认少计**：5 秒生成 + 5.055 秒参考，网关按 10 秒结算 USD 0.70，按供应商 11 计费秒应为 USD 0.77；修复方案待确认，不能只标 estimated |
| 统一错误体与 A5 | 网关研发 + Harness | JWT、scope、任务插件错误体口径一致；A5 `count_tokens` 交付范围明确 |
| 共同文档 V2.3 修订 | 双方 | Run ID、池路由、媒体接口、错误体、分页和 A5 口径一致 |
| 最终公网 / 内网入口 | 双方运维 | Base URL、DNS、安全组、证书续期和回退方式确认 |
| 能力表单类型切换残留 | 网关研发（前端） | 只读测试发现：未保存表单从 `image` 切到 `video` 后仍保留图片校验组和 Gemini 图片 JSON，模板却显示 custom；未保存、生产数据未受影响，缺陷待修 |
| HappyHorse / Grok 上游可用性 | 网关 + 上游 | 仍待上游确认（上游进度约 99%），不得据此宣称全部媒体模型已验证 |
| fast3 9:16 比例异常 | 网关 + 上游 | 历史异常仍在，未在本轮关闭 |

### 3.5 已废止的旧口径

- Run ID 上限曾按 64 校准；**2026-11-27 起放宽为必填 1–80 字符**，Request ID 仍为 1–64 字符；两个关联 ID 均只允许 `A-Z`、`a-z`、`0-9`、`-`、`_`，不强制前缀或 ULID。
- Nano Banana 当前使用同步 Gemini 图片协议，不返回 task id；旧异步 `/v1/videos` 说明不代表当前正式协议。
- A3 条目不等于当前均可直接调用；不得把历史 TA Token 模型或已下架 ID 当作当前在售模型。
- 异步视频 B1 没有真实 usage 时为 `usage_source=unavailable`、Token 字段 `null`、`split_known=false`，`total_tokens` 省略；这不是 0 Token。
- B1 `usage_unit=token`、B3 `billing_basis=token` 是当前字段限制，不表示图片或视频按 Token 计费，也不存在 B3 `usage_unit` 字段。
- `/api/pricing` 是通用定价展示接口，不是 A3，也不是 B3 对账依据。

### 3.6 历史基线

官方基线为 `QuantumNous/new-api` `v1.0.0-rc.48`，commit `706144769e5bed5a47b78721e3bb11da3cf4c0b9`；RC48 候选保留 Harness 的 A3 目录分流、内部账本、智能路由池与任务插件协议。历史构建和验收记录见第 06、07、10 号文档，不代表当前目录可调范围。

---

## 四、快速开始

**第 1 步：确认测试入口与鉴权配置**

使用 `https://testapi.soloai.chat`，参照 `02-auth-setup.md` 确认 JWKS URL、`iss`、`aud`、`sub`。不要在文档、日志或工单中粘贴真实 JWT。

**第 2 步：确认接口清单**

参照 `01-integration-guide.md` 第一节，确认接口路径、Scope 和当前错误体。A5 `count_tokens` 当前未交付。

**第 3 步：选择可复测模型**

参照 `12-retest-model-list-20261123.md`，不要仅凭 A3 条目或 `capabilities` 选择付费模型。

**第 4 步：准备请求头和资源池**

- 每次模型调用必须携带 `X-Harness-Request-Id`（1–64 字符）和 `X-Harness-Run-Id`（1–80 字符）。
- `chat` 使用默认池，也可显式传 `X-Route-Group: chat`。
- `image`、`video`、`plan` 必须显式传对应池；不存在的池返回 `403 access_denied`。
- 对账使用 Request ID 关联 B1/B3，不要用响应体 `model` 反查账本。

**第 5 步：联调与复核**

按 `04-acceptance-checklist.md` 从 P0 项开始验证。图片长请求超时后先查 B3 / 产物，再决定是否重试；视频任务只轮询原 task id，不因轮询超时盲目重提。

---

## 五、接口速查

| 编号 | 方法 | 路径 | Scope |
| --- | --- | --- | --- |
| A1 | POST | `/v1/chat/completions` | `gateway.chat` |
| A2 | POST | `/v1/responses` | `gateway.chat` |
| A3 | GET | `/v1/models` | `gateway.catalog.read` |
| A4 | POST | `/v1/messages` | `gateway.chat` |
| A9 | POST | `/v1beta/models/{model}:{action}` | `gateway.chat` |
| B1 | GET | `/internal/v1/gateway/usage-events` | `gateway.usage.read` |
| B1-batchGet | POST | `/internal/v1/gateway/usage-events:batchGet` | `gateway.usage.read` |
| B3 | GET | `/internal/v1/gateway/cost-records` | `gateway.cost.read` |
| B3-batchGet | POST | `/internal/v1/gateway/cost-records:batchGet` | `gateway.cost.read` |
| B4 | GET | `/internal/v1/gateway/health` | 无（仅需有效 JWT） |

- **B2 单次详情本期取消，未实现。**
- **A5 `count_tokens` 当前未交付**：Claude 路由未注册，Gemini `:countTokens` 返回 404。
- **`/api/pricing` 不是合同接口**：默认公开但可配置关闭或鉴权，不用于 A3 目录判断或 B3 对账。

---

## 六、联系与反馈

| 类型 | 说明 |
| --- | --- |
| 契约疑问 | 字段语义、事件规则或错误体不清晰 |
| 模型可用性 | 反馈具体模型、资源池、请求 ID 和观测时间，并对照第 12 号文档 |
| 缺陷报告 | 实际调用与第 11 号文档或 01 接入指南不符 |
| 配置交付 | JWKS URL 等非秘密配置；秘密凭据通过约定安全渠道交付 |

---

## 七、版本说明

本文档为 **V1.9（2026-12-10 修订）**。2026-12-10 增量：生产镜像升级为 `harness-api-20261210-962ad11`（commit `962ad1140`，CI `48496184260`、镜像构建 `48496142997`）；能力注册表 77 行（video 50 / plan 17 / image 10），`reference_video_billing` 改为扁平枚举、`input_modes` 为 9 值闭集、帧支持由输入模式派生；图片合同名校准为 Nano Banana `gemini_image_v1` / GPT Image `openai_image_v1`；线上 A3 真实 JWT 未复测，能力表单类型切换残留缺陷待修，HappyHorse/Grok 待上游确认。2026-12-09 增量（V1.8）：GW-001～GW-009 整改部署到 `8f3223f`，公网无凭据 `/v1/models` 返回 401、DeepSeek/GPT-6.2 真实请求通过，GPT Responses 上限为上游未遵守。2026-11-30 增量（V1.5）：480P 两个逻辑 ID 金丝雀上线，原 49 个精确 ID 保留，video 口径变为 51；真实付费验证正常 ID / `-noref` 各一笔，均 SUCCESS 并完成 B3 结算；`-noref` 参考视频守卫生效；异步任务 5xx/2xx 解析失败不自动换渠道；视频与 Gemini 图片 MIME 已按实际字节归一化。2026-11-27 增量：`X-Harness-Run-Id` 上限由 64 放宽为 **80 字符**（`X-Harness-Request-Id` 仍为 64）；账本列 `run_id` / `harness_run_id` 扩到 `varchar(96)`，升级顺序为先扩列再部署应用。2026-11-25 增量（V1.3）：21 个渠道与上游目录对齐，A3 变为 chat 26 / video 49 / image 10 / plan 17；7 个上游分组代表视频模型实测均 SUCCESS；OpenResty 长请求超时放宽到 600 秒；Nano Banana 1K/4K 公网通过，MIME 仍待修正。V1.2 的历史变化如下：

1. 测试 Base URL 统一为 `https://testapi.soloai.chat`。
2. Run ID 校准为必填、1–64 字符（2026-11-27 已放宽到 1–80），并明确合法字符与拒绝行为。
3. 补充 `X-Route-Group`：`chat` 为默认池，`image` / `video` / `plan` 必须显式传对应池。
4. 区分 A3 v10 目录声明与 2026-11-23 初步核实可调集合，不再承诺 A3 模型均可直接调用。
5. 明确 Nano Banana 同步协议、长请求超时、MIME 校验与超时后先查账本 / 产物的重试规则。
6. 明确异步视频 B1 `usage_source=unavailable`、Token 字段 `null`、`split_known=false`、`total_tokens` 省略。
7. 披露 B1 `usage_unit=token` 与 B3 `billing_basis=token` 的已知字段限制；媒体实际计费以 B3 `settled` 金额和提交时价格版本为准。
8. 按实际实现拆分 JWT / scope / 任务插件错误体，明确分页 clamp 200、BatchGet 100 ID / 500 事件、A5 404 和 `/api/pricing` 的非合同性质。

历史版本结论仅用于追溯；与本版不一致时，以本版及后续修订为准。
