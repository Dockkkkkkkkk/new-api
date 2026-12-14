# Harness × New API｜A3 模型目录结构更新

**日期**：2026-11-14（2026-11-08 初版，2026-11-14 更新，2026-11-17 增量补充，2026-11-23 口径校准，2026-11-25 目录对齐，2026-12-10 能力字段更新与后续增量）
**适用对象**：Harness 后端与模型列表页面
**变更范围**：仅模型目录 A3 及模型选择方式；B1/B3 账本接口沿用现有对接规范。

> 2026-11-17 增量（部署 revision `b04024190` 后实测 `GET /v1/models`）：`catalog_version` 由 `"7"` 变为 `"10"`。
> 2026-11-17 各资源池数量为：`chat` 26 个、`video` 83 个、`plan` 80 个、`image` 10 个、`audio` 0 个；2026-11-25 对齐后为 `video` 49、`plan` 17。
> `video` 池新增 3 个 Seedance 2.5 Flash 按秒规格，`plan` 池新增 2 个 Seedance 2.5 Flash 按次规格；
> 新增模型均已配置价格表达式，当时将 A3 返回集合理解为可路由且可计费；该口径已在 2026-11-23 校准，见下文“2026-11-23 口径校准”。
> 价格见下文“2026-11-17 增量”表。

> 2026-11-23 校准：A3 v10 的 `video=83`、`plan=80` 是历史目录候选数；按上游实时目录与抽样调用初步核实可调分别为 **49/17**。
> 2026-11-25 更新：21 个渠道的 `models` 已与上游 `/v1/models` 对齐，A3 直接返回 `video=49`、`plan=17`；TA token 22 档已移除。见 [`14-alignment-smoke-test-20261125.md`](./14-alignment-smoke-test-20261125.md)。

> 2026-11-14 更新：`image` 池已配置 10 个图片模型（4 个 GPT Image + 6 个 Nano Banana），
> 返回样例中的 `catalog_version` 为 `"7"`；`audio` 池仍为空。图片调用方式见
> [09-image-api-examples.md](./09-image-api-examples.md)。2026-11-08 的目录结构与
> 分区规则不变。

> **2026-12-10 能力字段更新**：生产镜像 `ghcr.io/uskyu/new-api:harness-api-20261210-962ad11`
> （commit `962ad1140`，CI `48496184260`，镜像构建 `48496142997`）。生产库 `model_call_capabilities`
> 共 **77 行**：`video` 50、`plan` 17、`image` 10。媒体池的 `model_capabilities` 已改为扁平能力字段：
> `reference_video_billing` 为枚举 `none` / `additive_ceil` / `separate_reference_price` /
> `conditional_io` / `unknown`，图片行固定 `none`，其余行存储值为空时投影为 `unknown`；
> `input_modes` 为 9 值闭集（新增 `image_edit`）；`supports_first_frame` / `supports_last_frame`
> 由 `input_modes` 派生，数据库旧布尔列保留但不再是权威来源；供应商、成本、内部备注、来源和
> 操作人字段不对外暴露。77 行为能力注册表行数；A3 只对当前上架且可计费的媒体模型返回
> `model_capabilities` 条目。77 行的 `reference_video_billing` 分布为 `none` 52、`additive_ceil` 20、
> `conditional_io` 2、`separate_reference_price` 2、`unknown` 1。
>
> 本轮 `request_contract.name` 共 6 个：`openai_video_v1` 56 条视频条目、`openai_video_minimax_v1`
> 4 条（MiniMax）、`openai_video_omni_v1` 6 条（Gemini Omni）、`openai_video_edit_v1` 1 条、
> `openai_image_v1` 4 条（GPT Image）、`gemini_image_v1` 6 条（Nano Banana）。Nano Banana 的合同名是
> `gemini_image_v1`，GPT Image 的合同名是 `openai_image_v1`，以 A3 `request_contract.name` 为准。
>
> 本轮**未用 Harness JWT 复测线上 A3 HTTP/ETag/304**（当前无可用 JWT）；上述 77 行数量、字段值
> 与 A3 投影规则已按生产库和代码核对。不能据此宣称全部媒体模型已完成生成验收：HappyHorse/Grok
> 仍待上游确认（上游进度约 99%），fast3 9:16 比例异常仍未关闭。

## 1. 本次调整

双方已沟通取消原有的 **economy / enterprise 业务档位**及模型列表的**二级分组**。Harness 直接读取模型 ID，不再根据供应商、价格、渠道或能力二次分组；上游渠道及路由由 New API 负责。

- **模型列表接口**：`GET /v1/models`（Harness JWT，需 `gateway.catalog.read`）。
- **前台四个展示分区**：文字模型、图片生成模型、视频模型、Plan 计划。
- **API 当前仍返回五个资源池**：`chat`、`video`、`image`、`audio`、`plan`。其中 `audio` 为预留，不进入本期四个展示分区。
- **实际调用**：使用对应 `models[]` 中的真实模型 ID 作为请求 `model`；普通文字调用不传 `X-Route-Group`，`video` 池模型传 `X-Route-Group: video`，`image` 池模型传 `X-Route-Group: image`，Plan 计划模型传 `X-Route-Group: plan`。
- **`capabilities`**：目前是**资源池级汇总**，不能代表池内每个模型均支持这些能力；尤其不能据此判断图片、视频的真实媒体能力。本期列表展示可忽略，媒体接口和可调模型以具体接口说明及第 12 号复测清单为准。
- **目录候选不等于可调**：`models[]` 中的条目只表示目录声明；是否可调取决于对应池内是否存在能服务该模型的启用渠道，以及上游当前是否仍提供该模型。
- **跨池重复合法**：同一模型可以合法出现在多个资源池，不应以“跨池交集必须为 0”作为验收标准；需要校正的是过期、跨组或已下架的渠道声明。

> 这里取消的是旧档位和列表二级分组，并不是删除网关内部按产品线配置的资源池。`models[]` 只表示目录候选，不保证当前可调；可调状态以对应池启用渠道、上游实时目录及 [`12-retest-model-list-20261123.md`](./12-retest-model-list-20261123.md) 为准。

### 2026-11-17 增量

2026-11-17 部署 revision `b04024190` 后实测 `GET /v1/models`，`catalog_version = "10"`，新增以下 5 个 Seedance 2.5 Flash 规格：

| 模型 ID | 资源池 | 计费方式 | 价格摘要 |
| --- | --- | --- | --- |
| `seedance2.5-flash-480p-second-1` | `video` | 按秒 | 0.05 / 生成秒；带参考两段式 0.09 + 0.05 |
| `seedance2.5-flash-720p-second-1` | `video` | 按秒 | 0.06 / 生成秒；带参考 0.13 + 0.065 |
| `seedance2.5-flash-720p-second-2` | `video` | 按秒 | 0.06 / 生成秒 |
| `seedance2.5-flash-480p-once-1` | `plan` | 按次 | 0.78 / 条 |
| `seedance2.5-flash-720p-once-1` | `plan` | 按次 | 0.95 / 条 |

- 3 个 `second` 规格进入 `video` 池（按秒计费），2 个 `once` 规格进入 `plan` 池（按次计费）；调用头分别沿用 `X-Route-Group: video` 与 `X-Route-Group: plan`。
- 这 5 个模型均已配置价格表达式。2026-11-17 当时认为未配置价格或暂无可用渠道的模型不会出现在 `models[]` 中；2026-11-23 复核发现，过期/跨组渠道声明仍可能进入 A3，因此出现在 `models[]` 中不等于当前可调。
- 2026-11-17 实测各池目录候选数量：`chat` 26、`video` 83、`plan` 80、`image` 10、`audio` 0；该数量是历史快照。2026-11-25 对齐后为 `video` 49、`plan` 17，见第 14 号报告。

### 2026-11-23 口径校准

| 池 | 2026-11-23 A3（历史） | 2026-11-25 A3（对齐后） |
| --- | ---: | ---: |
| `video` | 83 | **49** |
| `plan` | 80 | **17** |

- **目录已对齐**：2026-11-25 起 A3 直接返回 `video=49`、`plan=17`，不再包含已下架或跨组的虚条目；复测仍使用 [`12-retest-model-list-20261123.md`](./12-retest-model-list-20261123.md)。
- **跨池重复合法**：两个池可以引用同一供应商或同一模型；当前需要修正的不是“重复”，而是渠道声明了上游不提供或已下架的模型。
- **能力标签不能代表媒体能力**：A3 的 `capabilities` 是池级端点类型汇总，可能包含 `chat/stream/tools` 等通用标签，不能据此判断图片、视频的真实能力。
- TA Seedance Token 22 档已下架；历史 JSON 中保留这些 ID 仅用于说明旧响应结构，不得作为当前调用清单。

## 2. 请求示例

```http
GET /v1/models
Authorization: Bearer <HARNESS_JWT>
```

首次读取返回 HTTP 200；可保存响应头 `ETag`，下次携带 `If-None-Match`，目录未变时返回 HTTP 304（无响应体）。

## 3. 返回样例

以下为 **2026-11-14 的 82 实例真实样例（历史样例，已过时）**：`chat` 15 个模型，`video` 8 个 PAI 按次模型，`image` 10 个图片模型（4 个 GPT Image + 6 个 Nano Banana），`plan` 22 个 TA token 模型；`audio` 为空。`models` 按模型 id 字典序返回；模型 ID、版本及 ETag 以实际联调环境响应为准，模型集合会随渠道与价格变化。

> 历史样例提示：该 JSON 仅用于说明响应**结构**，其中 `catalog_version` 为 `"7"`、各池模型数量均为 2026-11-14 的旧值。2026-11-17 实测 `catalog_version = "10"`；2026-11-23 校准后，目录候选与初步可调清单分别见上文及 [`12-retest-model-list-20261123.md`](./12-retest-model-list-20261123.md)，本节 JSON 不再逐一重写。

> **TA token 下架标记**：下方历史 JSON 的 `plan.models[]` 中 22 个 `*-token-*` 模型均已下架，禁止作为当前调用清单。2026-11-25 对齐后 `plan` 直接返回 17 条可调模型，复测时必须使用第 12 号清单。

```json
{
  "object": "list",
  "data": [
    {
      "id": "chat",
      "object": "model",
      "display_name": "通用对话",
      "kind": "text",
      "models": ["claude-fable-5", "claude-fable-5-1", "claude-haiku-5-5", "claude-opus-4-8", "claude-opus-5", "claude-opus-5-5", "claude-sonnet-5", "claude-sonnet-5-5", "deepseek-flash", "deepseek-v4-pro", "glm-5.3", "glm-5.3-flash", "kimi-k3", "kimi-k3.1-pro", "kimi-k3.1-pro-highspeed"],
      "capabilities": ["chat", "stream", "tools"]
    },
    {
      "id": "video",
      "object": "model",
      "display_name": "视频",
      "kind": "video",
      "models": ["seedance2-1080p-once", "seedance2-480p-once", "seedance2-720p-once-1", "seedance2-720p-once-2", "seedance2-720p-once-3", "seedance2-fast-720p-once-1", "seedance2-fast-720p-once-2", "seedance2.5-720p-once"],
      "capabilities": []
    },
    {
      "id": "image",
      "object": "model",
      "display_name": "图片生成",
      "kind": "image",
      "models": ["Nano Banana 2.1 1K", "Nano Banana 2.1 2K", "Nano Banana 2.1 4K", "Nano Banana Pro 1K", "Nano Banana Pro 2K", "Nano Banana Pro 4K", "gpt-image-2.5-flare", "gpt-image-2.5-sunburst", "gpt-image-2.6-flare", "gpt-image-2.6-sunburst"],
      "capabilities": []
    },
    {
      "id": "audio",
      "object": "model",
      "display_name": "语音",
      "kind": "audio",
      "models": [],
      "capabilities": []
    },
    {
      "id": "plan",
      "object": "model",
      "display_name": "畅用计划",
      "kind": "video",
      "billing": "per_call",
      "models": ["seedance2-1080p-token-no-video", "seedance2-1080p-token-with-video", "seedance2-480p-token-no-video", "seedance2-480p-token-with-video", "seedance2-4k-token-no-video", "seedance2-4k-token-with-video", "seedance2-720p-token-no-video", "seedance2-720p-token-with-video", "seedance2-fast-480p-token-no-video", "seedance2-fast-480p-token-with-video", "seedance2-fast-720p-token-no-video", "seedance2-fast-720p-token-with-video", "seedance2-mini-480p-token-no-video", "seedance2-mini-480p-token-with-video", "seedance2-mini-720p-token-no-video", "seedance2-mini-720p-token-with-video", "seedance2.5-1080p-token-no-video", "seedance2.5-1080p-token-with-video", "seedance2.5-480p-token-no-video", "seedance2.5-480p-token-with-video", "seedance2.5-720p-token-no-video", "seedance2.5-720p-token-with-video"],
      "capabilities": []
    }
  ],
  "catalog_version": "7",
  "etag": "W/\"example-catalog-etag\""
}
```

### 3.1 媒体池 `model_capabilities` 字段（2026-12-10）

历史 JSON 保持不变；媒体池（`kind=video` 或 `kind=image`，含 `kind=video` 的 `plan` 池）现在按模型返回
`model_capabilities`，以 `models[]` 中的模型 ID 为键。非媒体池和空池不返回该字段；未出现在 `models[]`
的能力行不会返回；媒体池内已上架但没有能力行的模型仍会得到一个最小的 `unknown` 条目，供 Harness
区分“未配置”和“未上架”。

| 字段 | 说明 |
| --- | --- |
| `resource_pool` / `kind` | 该能力行所属资源池与媒体类型 |
| `input_modes` | 9 值闭集：`text_to_video`、`first_frame`、`last_frame`、`reference_image`、`reference_video`、`first_last_frame`、`text_to_image`、`image_edit`、`video_edit` |
| `aspect_ratios` / `resolutions` | 该模型声明支持的比例与分辨率 |
| `duration_min` / `duration_max` / `duration_step` | 连续时长范围与步长 |
| `fixed_durations` | 固定时长档位；与连续范围互斥使用 |
| `max_reference_images` / `max_reference_videos` / `max_reference_audios` | 参考图/参考视频/参考音频数量上限；`max_reference_audios=0` 表示不接受参考音频 |
| `supports_first_frame` / `supports_last_frame` | 由 `input_modes` 派生：`first_frame` 或 `first_last_frame` 为 true 时首帧为 true；`last_frame` 或 `first_last_frame` 为 true 时尾帧为 true。数据库旧布尔列保留，但不再作为权威来源 |
| `supports_audio` | 是否支持音频 |
| `supports_auto_duration` | 是否接受 `seconds=-1`（由供应商自动决定时长）；只有 true 时才可用自动时长，与 `aspect_ratios: adaptive` 是两件事 |
| `request_contract` | 对外请求合同，含 `name`、`endpoint` 与字段映射；合同名见 2026-12-10 说明 |
| `billing_basis` | `billing_second` / `per_request` / `per_image` / `token` |
| `reference_video_billing` | 扁平枚举：`none` / `additive_ceil` / `separate_reference_price` / `conditional_io` / `unknown`；图片行固定 `none`，空存储值投影为 `unknown` |
| `verification[]` | 逐条按 `input_mode` + `aspect_ratio`（以及可选 `resolution`）记录 `status` / `evidence_request_id` / `verified_at`；没有证据时返回一条 `status=unknown`，不会被省略 |

A3 投影不包含 `internal_vendor`、`internal_cost`、`billing_note`、`internal_note`、`source`、`updated_by`
等内部字段，也不包含 `verification[].note` 自由文本。

以下为投影后的示例片段（`verification` 仅截取一条，实际按 `input_mode` + `aspect_ratio` 逐条返回；该片段取自 2026-12-10 能力字段更新，未包含 3.2 的两个新增字段，`max_reference_audios` / `supports_auto_duration` 以 3.2 字段表和实际响应为准）：

```json
{
  "model_capabilities": {
    "seedance2-480p-second-1": {
      "resource_pool": "video",
      "kind": "video",
      "input_modes": ["text_to_video", "first_frame", "last_frame", "reference_image", "reference_video"],
      "aspect_ratios": ["21:9", "16:9", "4:3", "1:1", "3:4", "9:16", "adaptive"],
      "resolutions": ["480p"],
      "duration_min": 4,
      "duration_max": 15,
      "duration_step": 1,
      "max_reference_images": 9,
      "max_reference_videos": 3,
      "supports_first_frame": true,
      "supports_last_frame": true,
      "supports_audio": true,
      "request_contract": {
        "name": "openai_video_v1",
        "endpoint": "/v1/videos",
        "image_field": "image_with_roles",
        "video_field": "video_with_roles",
        "aspect_ratio_field": "aspect_ratio",
        "seconds_field": "seconds"
      },
      "billing_basis": "billing_second",
      "reference_video_billing": "additive_ceil",
      "verification": [
        {"input_mode": "text_to_video", "aspect_ratio": "16:9", "status": "declared"}
      ]
    }
  }
}
```

### 3.2 2026-12-10 后续增量：两个能力字段与表单收敛

A3 新增两个**可选、向后兼容**的能力字段：旧客户端忽略即可，现有字段、计费、路由、转发均不变；生产响应要等包含该改动的镜像部署后才带这两个字段：

| 字段 | 类型 | 语义 |
| --- | --- | --- |
| `max_reference_audios` | number | 参考音频数量上限；`0` 表示不接受参考音频 |
| `supports_auto_duration` | boolean | 仅当供应商接受 `seconds=-1` 时为 `true`，表示可由供应商自动决定时长；与 `aspect_ratios` 含 `adaptive` 是两件事：后者指画面比例自适应，不代表时长为自动 |

管理页同步收敛为**纯供应商规格编辑器**：日常表单只保留模型 ID、资源池、派生类型、输入模式、分辨率、宽高比、时长范围或固定时长、自动时长（仅视频），以及最大参考图/视频/音频数（视频、音频相关模型）；图片行隐藏仅视频字段。时长步长在表单中隐藏（新行默认 1，已有值保留）；验证记录、证据请求 ID、计费元数据、请求合同模板/JSON、内部供应商与成本字段不再参与日常编辑，但仍保留存储并在保存时原样保留；请求合同仅对新行自动匹配，未知图片合同不做猜测。声明的规格不再匹配时自动清理过期验证条目，已有证据不要求人工维护。该页只维护供应商规格，A3 自动同步，不承担认证、定价或协议开发职责。

能力列表页同样只承担规格展示职责：**不再显示验证列，也不再有验证状态筛选**；资源池与类型合并为单列，直接显示 `video` / `image` / `plan` 英文值；该列表头内置紧凑下拉，可在 `all` / `video` / `image` / `plan` 间直接切换（实测 77 / 10 / 17 条），便于分类查找。验证与否取决于上游提供的信息，不作为本页运营维护项。

生产 `20261210-ba8c76b` 已完成部署并回填两个新字段：77 行均无空值，48 行参考音频上限大于 0，6 行支持自动时长（`wan3.0-video-*` 六个型号）。

### 3.3 2026-12-11 生产能力 JSON 实测样本

2026-12-11 使用生产后台会话只读调用 `GET /api/harness/model-capabilities?page=1&page_size=100`，真实返回 77 条，`resource_pool` 分布为 video 50 / plan 17 / image 10，`kind` 分布为 video 67 / image 10；`max_reference_audios` 分布 0:29、3:16、5:19、10:13；`supports_auto_duration` 为 true 6 条 / false 71 条；`reference_video_billing` 分布 none 52 / additive_ceil 20 / conditional_io 2 / separate_reference_price 2 / unknown 1，与该文档种子完全一致（逐模型 0 差异）。

下列样本已移除行 id、时间戳、操作人和全部内部采购字段，只保留公开规格与一条验证记录示意：

```json
{
  "note": "Captured from GET /api/harness/model-capabilities?page=1&page_size=100 on 2026-12-11 (UTC). Internal fields and operator timestamps omitted.",
  "summary": {
    "total": 77,
    "resource_pool": {
      "video": 50,
      "plan": 17,
      "image": 10
    },
    "kind": {
      "video": 67,
      "image": 10
    },
    "max_reference_audios": {
      "0": 29,
      "3": 16,
      "5": 19,
      "10": 13
    },
    "supports_auto_duration": {
      "true": 6,
      "false": 71
    },
    "verification_entries": 1825
  },
  "sample": {
    "model_name": "wan3.0-video-prime-720p",
    "resource_pool": "video",
    "kind": "video",
    "input_modes": [
      "text_to_video",
      "first_frame",
      "last_frame",
      "reference_image",
      "reference_video"
    ],
    "aspect_ratios": [
      "adaptive",
      "16:9",
      "9:16",
      "1:1",
      "4:3",
      "3:4"
    ],
    "resolutions": [
      "720p"
    ],
    "duration_min": 2,
    "duration_max": 30,
    "duration_step": 1,
    "fixed_durations": [],
    "max_reference_images": 10,
    "max_reference_videos": 5,
    "max_reference_audios": 5,
    "supports_auto_duration": true,
    "supports_first_frame": true,
    "supports_last_frame": true,
    "supports_audio": true,
    "request_contract": {
      "aspect_ratio_field": "aspect_ratio",
      "endpoint": "/v1/videos",
      "image_field": "image_with_roles",
      "image_roles": [
        "first_frame",
        "last_frame",
        "reference_image"
      ],
      "name": "openai_video_v1",
      "seconds_field": "seconds",
      "seconds_type": "integer",
      "video_field": "video_with_roles"
    },
    "billing_basis": "billing_second",
    "reference_video_billing": "none",
    "verification": [
      {
        "input_mode": "text_to_video",
        "aspect_ratio": "adaptive",
        "resolution": "",
        "status": "declared",
        "evidence_request_id": "",
        "note": ""
      }
    ]
  }
}
```

注意：以上是**后台管理 API** 的真实响应，不是 Harness 的 A3。A3（`GET /v1/models`，Harness JWT）尚未实测，见 3.2 的说明；本样本不用于替代 A3 验收。

> V2 XLSX/DOCX 能力交付物生成于上述两个字段之前，尚不包含 `max_reference_audios` / `supports_auto_duration`；待代码验证通过后重新生成，本文档不宣称它们已包含这两个字段。

### 3.4 2026-12-13/14 上游分组与视频契约变更及对齐记录

> 本节记录 2026-12-13 供应商周末运维后的真实状态、我方已执行的对齐动作，以及 2026-12-14 的生产实测结果。**当前视频调用口径以本节为准**，3.1–3.3 与第 12 号文档中的旧模型清单（2026-11-23 快照）已过期。

#### 3.4.1 供应商侧变更（已实测确认）

| 项 | 变更前 | 变更后 |
| --- | --- | --- |
| 可分配分组 | 21 个按厂商/计费方式命名的组 | **19 个按 `A（号池）/S（直连）` 命名的组**，另保留 `TA-其他视频模型分组`、`video-line-v1-*`、`图片*`、`Max plan-视频专区`、`Wan 按秒`、`Magi 按秒`、`seedance-系列视频（按秒）` |
| 模型总数 | 116 | **100** |
| 视频模型命名 | API ID（如 `seedance2-480p-second-1`） | **展示名**（`Seedance 2.0 720P`、`Wan 3.0 480P`、`Kling 4.0 1080P`、`HappyHorse 1.1 720P`、`Magi 2 1080P`），变体合并 |
| 文本/图片模型 | API ID | 基本保持 API ID |
| 旧 API ID | — | **仍可作为别名路由**，但必须遵守新字段契约 |
| 上游任务插件 | `sora@1.1.8` | **`sora@1.1.13`**，新增「正式路由」（formal route）入参校验 |
| 视频请求契约 | `seconds` 可为 4 起；接受 `aspect_ratio` / `size` / `resolution` | **`seconds`/`duration` 最小 5 秒**；**不接受** `aspect_ratio` / `size` / `resolution`（返回 `Unsupported formal route input`） |
| 新增模型 | — | `gpt-6.3-astra`、`gpt-6.1-sol-Ultrafast`、`gpt-6.2-astra-Ultrafast`、`gpt-6.2-sol-Ultrafast`、`gemini-4-carbon-high`、`magi2-1080p-onc`（展示名 `Magi 2 1080P`）等 |

订阅侧影响：2026-12-13 的自动同步把渠道 `models` 按上游新列表重写为展示名，导致使用旧 API ID 的调用出现「目录有、调用无路由」。**这不是目录口径问题，是上游改名后的同步副作用。**

#### 3.4.2 我方已执行的对齐（2026-12-14）

| 动作 | 结果 |
| --- | --- |
| 上游令牌分组 | 15 个失效令牌改到新组；`pai-wan3.0-按秒` 移至 `Wan 按秒`；改前全部返回「无权访问 XXX 分组」，改后 403 消失，真实调用 200 |
| 生产渠道 `group` + `models` | 21 个渠道更新；**同时保留旧 API ID（作为别名）与上游展示名**，共 307 条 abilities |
| 渠道插件绑定 | **补回 `settings.task_extend_plugin_keys=["supplyvideo"]`**（12 个 type-60 视频渠道）。缺失时所有视频请求返回 `invalid api platform: 60` |
| `GroupRatio` | 19 个新组按上游倍率写入（0.75/0.65/0.51/0.45/0.4/0.38/0.15/0.05/1） |
| `pricing_group_order` | 19 个新组按倍率升序 |
| `UserUsableGroups` | 19 个新组及其描述，令牌分组鉴权恢复 |

备份：变更前已在生产服务器留存三份完整备份（channels / abilities / options，2026-12-13 两份、2026-12-14 一份），可按需回滚。

#### 3.4.3 2026-12-14 真实付费实测

| 类别 | 结果 |
| --- | --- |
| 视频（按新契约：`seconds=5`、不带 `aspect_ratio`） | `seedance2-480p-second-1`、`kling4-720p-second-no-video`、`wan3.0-video-480p` **三个代表模型全部 `completed 100%`** |
| 视频（旧测试口径：`seconds=4` + `aspect_ratio`） | 0/79 接受：400（时长低于 5 / 字段不支持）+ 502（突发并发限流）+ `invalid_api_platform`（展示名模型不在插件列表） |
| 文本 | 首轮重度并发 41/66；国模/Grok 的 502 为瞬时限流，重测 200；真实不可用：`gemini-4-argon`(404)、`gemini-4-carbon`/`hydrogen`/`neon`(403)、`gemini-4-carbon-high`(503)、`gpt-6.1-terra`(503 上游繁忙) |
| 图片 | GPT Image 4 个经 `/v1/images/generations` 200；Nano Banana 6 个**必须**走 `/v1beta/models/{URL编码模型}:generateContent`，走 OpenAI 图片端点会返回 500 |

#### 3.4.4 剩余待修（需要改插件代码并重新构建镜像）

| # | 问题 | 修法 | 影响范围 |
| --- | --- | --- | --- |
| 1 | 能力目录 `duration_min=4`，上游要求 ≥5 | 更新能力行与插件 PAI 家族 `minSeconds` | 全部 Seedance 按秒 |
| 2 | 插件对 PAI/Wan 家族仍发送 `aspect_ratio` | 新契约下不再发送 | 全部视频 |
| 3 | 展示名模型（`Wan 3.0 *`、`Magi 2 1080P`）不在 `supplyvideo` 模型列表 | 插件 models 增补，或将 A3 统一改为展示名 | Wan / Magi |
| 4 | 同步报 27 个定价导入错误（`usage key "reference_seconds" is not declared`） | 插件 `usageSchema` 补 `seconds` / `output_seconds` / `input_seconds` / `reference_seconds` | 按秒计费模型的定价导入 |
| 5 | A3 模型命名策略未定 | 二选一：统一用上游展示名，或保留 API ID 别名并锁定 | Harness 契约 |

#### 3.4.5 给 Harness 的当前调用建议

- 视频调用：`seconds` 取 **≥5** 的整数；**不要**发送 `aspect_ratio`、`size`、`resolution`。
- 模型 ID：优先使用 A3 `models[]` 公布的 ID；上游展示名与旧 API ID 目前均可路由，但以 A3 为准。
- 图片：Nano Banana 走 Gemini 原生 `generateContent`，GPT Image 走 OpenAI `images/generations`，以 `model_capabilities.*.request_contract.name` 为准。
- 突发并发请控制在低速率（建议 ≥3 秒间隔），否则上游会返回 502。

### 3.5 2026-12-14 全量可用性实测（交付口径）

**网关版本**：`harness-api-20261214-aa9adb7`（commit `aa9adb741`，`supplyvideo` 插件 1.5.3；此前 466e559 为逻辑 ID 下线版本，2ed9947 为 403 热修版本）
**上游快照**：`pricing_version=a42d372ccf0b5dd13ecf71203521f9d2`，100 个模型 / 19 个可分配分组
**同步状态**：最近一次同步 `success`，0 错误，9 条定价全部导入
**实测规模**：124 项（文本 66 / 图片 10 / 视频 48），全部为真实付费调用

#### 3.5.1 总体结果

| 类别 | 提交 | 通过 | 失败 | 说明 |
| --- | ---: | ---: | ---: | --- |
| 文本 | 66 | **56** | 10 | 6 个 Gemini 型号上游不可用、1 个 GPT 型号上游繁忙、3 个 Grok 请求超时 |
| 图片 | 10 | **10** | 0 | GPT Image 4 + Nano Banana 6，端点全部正确 |
| 视频 | 48 | 受理 36 | 提交失败 12 | 已受理中：**18 个 completed**、1 个上游失败、**17 个上游卡住**（见 3.5.3） |

#### 3.5.2 文本失败明细

| 分组 | 模型 | 状态 | 原因 |
| --- | --- | ---: | --- |
| Gemini-A分组-号池 | `gemini-4-argon` | 404 | 上游：模型当前不可用 |
| Gemini-A分组-号池 | `gemini-4-carbon-high` | 503 | 上游：模型当前不可用 |
| Gemini-S分组-直连 | `gemini-4-argon` / `gemini-4-carbon` / `gemini-4-hydrogen` / `gemini-4-neon` | 403 | 上游：服务暂时不可用 |
| GPT-A分组-号池 | `gpt-6.1-terra` | 503 | 上游：服务繁忙 |
| Grok-A/S | `grok-4.5` / `grok-4.6` | 超时 | 客户端 90 秒超时；重测 `grok-4.5` 曾返回 200，属瞬时限流 |

#### 3.5.3 视频：上游卡住 17 个（当前最主要问题）

17 个任务创建后 21 秒即停在 `in_progress / progress=30`，**70 分钟以上未再更新**；成功任务耗时 1.8–8.8 分钟。直查上游同一 task id 返回同样的冻结状态，**问题在上游任务队列，不在网关**。

| 上游 task id | 本地 task id | 模型 | 已卡住(分钟) |
| --- | --- | --- | ---: |
| task_PoYMSbWU6wl9iBeff1vXSgvq1ZNgYf0k | task_zbBbm9LmKkOinIsawWD1Ne9Jl1YErpI2 | Seedance 2.5 720P | 78 |
| task_Ilew0rDENw3mVm8uBpsfOYFNBJnYnHxX | task_Ah39C323GH8r8wypz4Wuw67DcapEAnMK | Seedance 2.5 1080P | 78 |
| task_hpA2VjpkBAJlhuUawb310pAfMDCohiYH | task_a34xTUMfRqXeJwXg84a9WtKGzqsTkSCH | Seedance 2.5 Flash 720P | 78 |
| task_GrRQAdk9YPrNFd4Cx79cNqXi1CECm4mF | task_0SPk7vNijbohIJQYisUCAyJvZYLMG00S | Seedance 2.5 Pro 4K | 78 |
| task_cJNCWScVP0whzeaJkBIeQxHQTJwt9JLO | task_F44mCWmqS0cuoyJBLwniPcGS8JHPFb0U | Seedance 2.0 1080P（Max Plan） | 78 |
| task_uuy48dtXP8d8ZtGxYMV7EyV9w4FT5K2D | task_EYB2DoypfjiweS7AanMe6icIml9OaouI | Seedance 2.0 Fast 480P（Max Plan） | 78 |
| task_7l8rVAMtGwy9Bu1SKF4Kqj7TdY0c7tUS | task_5n8ir0QArxh1EnrD3vPvOh2OTvRp8rmw | Seedance 2.0 Fast 720P（Max Plan） | 78 |
| task_HF1GU2ZeBqTW3omLDY0vWqhbHI1rjmxl | task_Uzl24Ea7ouTE2brgFShQO3aarlI4lEQS | Seedance 2.5 480P（Max Plan） | 78 |
| task_ZHLA9965xePjKuQT7yDA0Yt7GJnrIwgO | task_7ZRXKyVhAP6OAS9j737A1jDW7ePAR7NG | Seedance 2.5 720P（Max Plan） | 78 |
| task_eTHbFTxLlBjHuV3ofA3HcML1NGAWCnlN | task_umv3WJKFRaSmidtkiDCH1MuiSlmof7U6 | Seedance 2.5 Flash 480P（Max Plan） | 78 |
| task_ozPwJ0VQqXNT9yyAsJsZLXpQ9H0nUMrs | task_epCBXSXNJUFArUpm8BYcx2AQSPawgPLQ | Seedance 2.5 Flash 720P（Max Plan） | 78 |
| task_QEH880GRc7gphSH2CsR3SWxRGQsAS4P2 | task_nrIDAIfUIP0XBYq1TGSIL58qDtN3ODYk | Wan 3.0 480P | 78 |
| task_cmc4CUWLKcRWXBu0gvAE5E7UZsdAIY70 | task_h11jMo3yquXn1zgAJATSefzOneSdk0QO | Wan 3.0 720P | 78 |
| task_p1ulyfzt2DFkUXBygOrq0DOBdWj3UakB | task_rnL7fbWkD8eZyim9TowCWEaKgeZojqBg | Wan 3.0 1080P | 78 |
| task_MHMCTgUCaOsVxZoGdqpY0nl5XO6BBJV5 | task_i1ctNgIiZhUpzwooZaOFlvhDiVuUdLC4 | Wan 3.0 720P（Max Plan） | 78 |
| task_UjeqGzud64Ro3d3E8n6yFLewmbH9lObR | task_c2ozynhYPXqEzeTNcQeyDluPxL4UQ5O6 | Wan 3.0 1080P（Max Plan） | 78 |
| task_OYVesNNRtxfQ2fd2Tm5ABZAU5vBDOuWD | task_uAg1L2vbcFgW6gDBzuffOaNhezOe9BT6 | Magi 2 1080P（Max Plan） | 77 |

**请供应商按上表上游 task id 核查队列。** 我们的网关默认 72 小时才判超时退款，当前这些任务仍在正常轮询。

#### 3.5.4 视频提交失败 12 个的分类

| 类型 | 数量 | 说明 |
| --- | ---: | --- |
| 测试脚本参数问题（非网关缺陷） | 10 | `gemini-omni-*` 不应传 `seconds`（按次固定时长）；`MiniMax-*-first-last-frame` 必须传 `images`；`HappyHorse Edit` 的参考视频 URL 不可达；`Magi 2 1080P` 测试时误选了 TA 分组 |
| **网关逻辑 ID 被同步删除** | 2 | `seedance2-480p-second` / `seedance2-480p-second-noref` 是本地逻辑 ID，上游不存在；按「上游为唯一来源」的同步策略，其 ability 已被清理，当前返回 503。**是否保留需业务确认** |

#### 3.5.5 结论

- **图片链路 100% 可用**；文本 56/66 可用，其余为上游侧不可用或瞬时限流。
- **视频链路已验证可用**：18 个模型完成出片，覆盖 Seedance 2.0/2.5、Wan、Kling、HappyHorse、Grok 展示名；失败集中在**上游队列卡死**（17 个）与两项本地逻辑 ID 策略。
- 同步链路已修复：0 错误、定价全部导入、连续同步 0 变更。

### 3.6 2026-12-14 403 回归热修、能力行补齐与 9:16 实测

#### 3.6.1 403 回归：根因与修复（我方配置问题）

**现象**：Harness 以 163 个型号纯 HTTP 全量实测，`GET /v1/models` 与全部模型调用均返回 `403 无权访问 TA-seedance分组 分组`，未进入渠道选路。

**根因**：Harness JWT 映射的内部令牌为 token id=5（`codeplanvip`），其 `tokens.group` 是 `TA-seedance分组`。2026-12-14 分组对齐时把 `UserUsableGroups` 整体替换为上游 19 个新组，删除了该旧组；同一操作还删除了 `default` 与 `vip`，导致 **85 个 default 组令牌与 18 个 vip 组令牌同样会 403**。这是**我方配置回归**，不是模型或 Harness 侧问题。

**修复（配置级，未改鉴权代码）**：

| 动作 | 结果 |
| --- | --- |
| 16 种旧组名令牌按 1:1 迁移到新组（倍率保持不变） | ✅ |
| `UserUsableGroups` 补回 `default` / `vip` / `svip` / `admin` | ✅ |
| `GroupRatio` 补回上述 4 组（倍率 1） | ✅ |
| token 5 组变为 `Max plan-视频专区`（倍率同 1） | ✅ |
| 用 token 5 实际请求 `GET /v1/models` | **200**（修复前 403） |
| 用 default 组令牌请求 | **200** |

> 说明：`/v1/models` 200 证明令牌鉴权层已恢复，但**不等于 163 个模型调用全部通过**。真正的 163 项复测需 Harness 使用自己的 JWT 执行；我方无法代签其 JWT。

#### 3.6.2 能力行补齐与历史逻辑 ID 下线

| 动作 | 说明 |
| --- | --- |
| 新增 35 个展示名能力行 | `source=display-migration`，由对应 API ID 能力行迁移；`verification.status=declared`，并注明「上游已合并该展示名，变体差异待实测」 |
| `model_call_capability_seed` 与生产表同步 | seed 110 行（原 77 行 - 2 个逻辑 ID + 35 个展示名）；生产表 110 行 |
| Seedance 时长口径 | 生产 28 条 `duration_min` 已改为 5；seed 中所有 Seedance 行 `duration_min≥5` |
| 逻辑 ID 下线 | `seedance2-480p-second` / `-noref` 从渠道、abilities、能力表、seed 与插件模型注册表移除；渠道 1001–1003 已置为 `status=0`。镜像 `harness-api-20261214-466e559` 实测两者已返回 503 |

#### 3.6.3 9:16 竖屏受控实测（含成片分辨率核验）

测试条件：`seconds=5`、`aspect_ratio=9:16`、同一提示词；成片下载后用 ffprobe 读取实际分辨率，**不以 HTTP 200 作为竖屏证据**。

| 家族 / 模型 | 传 `aspect_ratio=9:16` | 成片实际分辨率 | 结论 |
| --- | --- | --- | --- |
| Wan 3.0 480P（PAI 展示名） | **400 `Unsupported formal route input`** | — | **不接受 `aspect_ratio`**；不传时正常出片，成片 **854×480 横屏**，竖屏不可控 |
| wan3.0-video-480p（TA Wan） | 200 | **480×854** | 支持 9:16；TA 的 Wan API ID 与 PAI 展示名契约不同 |
| Kling 4.0 720P | 200 | **720×1280** | 支持 9:16 |
| HappyHorse 1.1 720P | 200 | **720×1280** | 支持 9:16 |
| Grok Video 1.5 720P | 200 | **704×1280** | 支持 9:16 |
| Seedance 展示名 | 400（插件层拒绝） | — | 一律不接受 `aspect_ratio`（见 3.4.4 #2） |

**给 Harness 的结论**：横竖屏控制只在 Kling / HappyHorse / Grok / **TA Wan（`wan3.0-video-*` API ID）** 可用；**PAI Wan 展示名（`Wan 3.0 *`）与 Seedance** 不支持 `aspect_ratio`，PAI Wan 默认输出横屏，不能把「自动补 16:9/auto」当成竖屏支持。

#### 3.6.4 12-11 遗留 35 笔任务 B1/B3 核账（更正口径）

按 `harness_request_id` 查询：**35 个请求均存在 B1 `stream=ue` 事件**（各 1 条），B1 用量来源为 token/unavailable（异步媒体无上游用量时的既有设计）；B3 已结算，35 个任务 quota 合计 **9,140,000**，即 **18.28 USD**，与 B3 结算金额一致，**暂未发现重复扣费**。

此前「B1 命中 0/35」的表述应更正为：按 `harness_request_id` 可查到 35 条 B1 事件；B1 Token 字段为空不代表未产生事件。

### 3.7 163 项清单模拟结果（我方令牌视角，非 Harness JWT）

**方法**：按 Harness 提供的 163 项 CSV 请求体逐项构造。
- 文本 38 项、图片 10 项：**真实调用**（我方分组令牌）。
- 视频 78 项、Plan 33 项：**零成本路由探针**（去掉 `prompt` 触发插件校验，不创建任务、不扣费）；返回 `400 field prompt is required` 判定为「已路由」，返回 503/404 判定为「无路由」。
- 旧逻辑 ID 2 项、TTS 探测 2 项单独标记。
- **A3（`GET /v1/models`）未包含在本模拟中**：A3 需要 Harness JWT，只能由 Harness 复测。

| 类别 | 数量 | 结果 |
| --- | ---: | --- |
| 文本 | 38 | **33 通过**；5 失败 |
| 图片 | 10 | **10 通过** |
| 视频（路由） | 78 | **78/78 已路由** |
| Plan（路由） | 33 | **33/33 已路由** |
| 旧逻辑 ID | 2 | 修复前仍可作为上游别名路由；插件侧移除后返回 503（随下一镜像生效） |
| TTS 探测 | 2 | 跳过，不计入通过率 |

**文本 5 项失败（均为上游侧，非路由/鉴权问题）**：

| 模型 | 状态 | 原因 |
| --- | ---: | --- |
| `gemini-4-argon` | 403 | 上游：服务暂时不可用 |
| `gemini-4-neon` | 403 | 上游：服务暂时不可用 |
| `gemini-4-carbon-high` | 503 | 上游：模型当前不可用 |
| `gpt-6.1-terra` | 503 | 上游：服务繁忙 |
| `grok-4.5` | 404 | 上游：分组 `Grok-xAI` 不支持该模型 |

**边界说明**：路由探针证明「模型可被选路、插件可解析」，不等于「上游一定能出片」；出片证据见 3.5（18 个 completed）与 3.6（9:16 四个家族成片）。完整的 163 项终态复测仍需 Harness 用自身 JWT 执行。

### 3.8 对外复测口径与供应商待办（2026-12-14，`466e559`）

#### 3.8.1 Harness 复测通知要点（可直接转发）

- **版本**：现网 `harness-api-20261214-aa9adb7`（commit `aa9adb741`）。
- **测试分类必须写清**：文本 33/38、图片 10/10 为真实调用；视频 78/78、Plan 33/33 为零成本路由探针，不代表任务生成/结算通过；两个旧逻辑 ID 预期 503；两个 TTS 探测跳过。
- **A3 未测**：我方没有 Harness JWT 私钥，`GET /v1/models`（含 ETag 304）与 163 项正式复测需 Harness 用自己的 JWT 执行。
- **复测输出要求**：逐项记录模型 ID、HTTP 状态、请求 ID；报告分别列出「真实调用 / 路由探针 / 预期下线项 / 跳过项」，**不得把路由可达率写成生成成功率**。
- **Wan 口径**：PAI Wan 展示名（`Wan 3.0 *`）传 9:16 返回明确 400；TA Wan API ID（`wan3.0-video-*`）支持 9:16，成片 480×854。
- **B1/B3 口径**：12-11 遗留 35 笔任务按 `harness_request_id` 查到 35 条 B1 `stream=ue`；B3 合计 9,140,000 quota = 18.28 USD，金额一致，暂未发现重复扣费。

#### 3.8.2 供应商待办：文本上游失败项（未恢复前不得写成网关已支持）

| 模型 | 状态 | 上游错误 | 处理建议 |
| --- | ---: | --- | --- |
| `gemini-4-argon` | 403 | 上游服务暂时不可用 | 供应商确认修复或下架 |
| `gemini-4-neon` | 403 | 上游服务暂时不可用 | 同上 |
| `gemini-4-carbon-high` | 503 | 模型当前不可用 | 同上 |
| `gpt-6.1-terra` | 503 | 服务繁忙 | 供应商确认容量/分组 |
| `grok-4.5` | 404 | 分组 `Grok-xAI` 不支持该模型 | 供应商确认分组归属或下架 |

#### 3.8.3 供应商待办：定价缺口（不得自行填价）

| 模型 | 现状 | 处理建议 |
| --- | --- | --- |
| `seedance2.5-pro-4k-second-1` | `/api/pricing` 单价 0、无表达式 | 供应商补价，否则从 A3 排除 |
| `seedance2-fast-720p-second-3` | 同上 | 同上 |
| `seedance2-720p-second-3` | 同上 | 同上 |
| `seedance2-fast-480p-once-1` | 同上 | 同上 |
| `seedance2.5-480p-once-1` | 同上 | 同上 |
| `Magi 2 1080P` | 不在 `/api/pricing` 中 | 供应商补价或下架 |

> 上述 6 项在补齐定价前**不计入可正常计费通过的型号**；A3 侧按「无价不公布」规则处理。

#### 3.8.4 PR #4 处理结论

- **auth 防御性改动**（`8c6958ca`）：对已验签 Harness 主体，若令牌组已失效则回退到用户组，不再 403。方向合理，属于纵深防御；由于我方已在配置层完成修复，本轮**不合并**，留作单独评审与测试后再决定。
- **插件改动**（`066c8685`）：其中 3 项已吸收进 `aa9adb741`：
  1. `Seedance 2.5 Pro 4K` 的展示名目标改为 `seedance2.5-pro-4k-second-1`；
  2. 计费判定函数通过 `resolveTargetModel` 解析展示名（修复展示名完成计量缺 `seconds`/`reference_seconds` 的问题）；
  3. Kling 展示名 `videoMode` 改为 `optional`（上游已合并参考视频变体）。
- **不整支合并 PR #4**：其基线早于本轮多项修复，直接合并会产生冲突与重复逻辑；以 `aa9adb741` 为准。

## 4. Harness 接入要点

| 展示分区 | 使用的 `data[].id` | 识别规则 | 调用头 |
| --- | --- | --- | --- |
| 文字模型 | `chat` | `kind=text` | 不传 `X-Route-Group` |
| 图片生成模型 | `image` | `kind=image` | 当前 10 个模型；传 `X-Route-Group: image`。A3 `model_capabilities.<模型>.request_contract.name` 是合同名权威来源：GPT Image 4 个为 `openai_image_v1`，走同步 `POST /v1/images/generations`；Nano Banana 6 个为 `gemini_image_v1`，走 Gemini 同步 `POST /v1beta/models/{URL编码模型}:generateContent` |
| 视频模型 | `video` | `kind=video`，无 `per_call` | `X-Route-Group: video` |
| Plan 计划 | `plan` | `billing=per_call`，独立于视频列表 | `X-Route-Group: plan` |

- 每个分区直接展开 `models[]`，无需再建立第二层分组；`models: []` 表示暂无可用模型。
- 媒体池的逐模型能力与合同名以 `model_capabilities` 为准；顶层 `capabilities[]` 仍是池级端点类型汇总，不能替代逐模型判断。
- `audio` 目前仅保留接口结构，不进入展示。未来如果接入语音，优先根据实际业务引入 TTS；**本次不要求定义 TTS/ASR 二级分类，也不承诺语音接口可用**。
- 旧 `/api/harness/catalog` 的 `groups[]` 结构**不再作为 Harness 的模型列表对接依据**。
- B1/B3 账本、关联 ID 和 JWT 的详细规则请继续参考既有联调文档；本说明只替换模型列表部分。

**完整接口指南**：[`01-integration-guide.md`](./01-integration-guide.md)
