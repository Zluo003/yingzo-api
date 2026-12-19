# MaiToken Seedance 视频上游配置

下游继续使用平台域名、平台 API Key 与现有统一视频异步接口（`POST /v1/videos`、`GET /v1/videos/{id}`）及规范模型名 `seedance-*`，无需更换接入方式，也无需持有上游 Key。

`maitoken`（`https://api.mai-token.com`）视频适配器在承接 HappyWan（见 [HAPPYWAN_VIDEO_API.md](./HAPPYWAN_VIDEO_API.md)）的基础上，扩展支持 Seedance 2.0 / 2.5 / 2.6 全系 7 款模型。上游对应 MaiToken 的 **`sdj分组`**（在 MaiToken 控制台创建 API Key 时须选择 `sdj分组`，分组倍率为 `1.0`）。通道隔离与客户端查价契约另见 [SEEDANCE_VIDEO_CHANNELS.md](./SEEDANCE_VIDEO_CHANNELS.md)。

## 7 款模型映射表

勾选对应模型后，适配器默认按以下映射向上游发送模型名；如需覆写，可在账号 `credentials.model_mapping` 中为单个模型配置自定义上游名（未配置或为空时回退下表默认值）：

| 网关规范模型名 | MaiToken 默认上游模型名 | 上游分组 | 定位说明 |
| --- | --- | --- | --- |
| `seedance-2.0` | `sdj-2.0` | `sdj分组` | 2.0 高速稳定版，支持 480p–4K、4–15 秒 |
| `seedance-2.0-fast` | `sdj-2.0-fast` | `sdj分组` | 2.0 极速版，支持 480p / 720p、4–15 秒 |
| `seedance-2.0-mini` | `sdj-2.0-mini` | `sdj分组` | 2.0 轻量经济版，支持 480p / 720p、4–15 秒（含参考视频 ≥ 5 秒） |
| `seedance-2.5` | `sdj-2.5` | `sdj分组` | 2.5 高速稳定版，支持 480p–4K、4–30 秒、编辑/延长与样片升级 |
| `seedance-2.5-flash` | `sdj-2.5-flash` | `sdj分组` | 2.5 高速版，支持 480p / 720p、4–30 秒、视频编辑（不支持延长） |
| `seedance-2.6` | `sdj-2.6` | `sdj分组` | 2.6 高清旗舰版，支持 720p / 1080p / 4K、4–30 秒、参考/编辑/延长 |
| `seedance-2.6-flash` | `sdj-2.6-flash` | `sdj分组` | 2.6 极速高性价比版，支持 720p / 1080p、4–30 秒、参考/编辑/延长 |

`credentials.model_mapping` 示例（仅在需要覆盖默认上游名时填写）：

```json
{
  "seedance-2.5": "sdj-2.5",
  "seedance-2.5-flash": "sdj-2.5-flash",
  "seedance-2.6": "sdj-2.6",
  "seedance-2.6-flash": "sdj-2.6-flash"
}
```

## 规格与能力差异矩阵

| 网关模型名 | 分辨率（网关规范 → 上游值） | 时长（整数秒） | 画幅 `ratio` | 参考素材上限（图 / 视 / 音 / 总数） | `omni_reference_task_type` | `draft` / `draft_task` |
| --- | --- | --- | --- | --- | --- | --- |
| `seedance-2.0` | `480p` / `720p` / `1080p` / `4K` → `4k` | `4`–`15`（网关不开放 `-1`） | 6 固定 + `adaptive` / `auto` | 9 / 3 / 3 / — | **不支持（传即 400）** | 不支持 |
| `seedance-2.0-fast` | `480p` / `720p` | `4`–`15`（网关不开放 `-1`） | 6 固定 + `adaptive` / `auto` | 9 / 3 / 3 / — | **不支持（传即 400）** | 不支持 |
| `seedance-2.0-mini` | `480p` / `720p` | **`4`–`15`，含参考视频必须 `5`–`15`**（网关不开放 `-1`） | 6 固定 + `adaptive` / `auto` | 9 / 3 / 3 / — | **不支持（传即 400）** | 不支持 |
| `seedance-2.5` | `480p` / `720p` / `1080p` / `4K` → `4k` | `4`–`30`（带参视支持 `-1`） | 6 固定 + `adaptive` / `auto` | 30 / 10 / 10 / 50 | `auto`（兼容 `reference`）/ `edit` / `extend` | **支持**（`480p` 样片 → `1080p` / `4K` 正片） |
| `seedance-2.5-flash` | `480p` / `720p` | `4`–`30`（带参视支持 `-1`） | 6 固定 + `adaptive` / `auto` | 网关统一 10 / 5 / 5 / 20（上游无参视 30/0/10，有参视 10/5/5） | `auto`（兼容 `reference`）/ `edit`；**不支持 `extend`** | 不支持 |
| `seedance-2.6` | `720p` / `1080p` / `4K` → `4k`（**无 `480p` / `2K`**） | `4`–`30`（**不支持 `-1`**） | **仅 6 固定（不支持 `adaptive` / `auto`）** | 30 / 10 / 10 / 50 | `reference` / `edit` / `extend` | 不支持 |
| `seedance-2.6-flash` | `720p` / `1080p`（**无 `480p` / `4K`**） | `4`–`30`（**不支持 `-1`**） | **仅 6 固定（不支持 `adaptive` / `auto`）** | 10 / 5 / 5 / 20 | `reference` / `edit` / `extend` | 不支持 |

6 种固定画幅统一为：`21:9`、`16:9`、`4:3`、`1:1`、`3:4`、`9:16`。未传 `resolution` 时默认 `720p`；网关向 MaiToken 发送的分辨率值统一转为小写（如 `4K` → `4k`）。

### 关键能力边界与校验规则

1. **首帧与首尾帧规则**：全系 7 款均支持单首帧（`first_frame`）与首尾帧过渡（`first_frame` + `last_frame`），各最多 1 张；传入 `last_frame` 时必须同时传入 `first_frame`（单独传尾帧会被拒）；首尾帧**不可与参考素材（`reference_image` / `reference_video` / `reference_audio`）混传**。
2. **参考素材与 URL 要求**：
   - 参考视频支持 `MP4` / `MOV`，单文件 ≤ `200 MiB`；2.0 系列单段 `2`–`15` 秒且合计 ≤ `15` 秒，2.5 / 2.6 系列单段 `2`–`30` 秒且合计 ≤ `30` 秒（2.6 系列建议帧率 `24`–`60 fps`）。
   - 参考音频必须搭配至少 1 张参考图或 1 段参考视频（不可仅传纯音频参考）。
   - MaiToken 上游仅接受公网可匿名访问的 HTTP(S) 直链（网关复用统一素材处理流程，支持平台上传、`attachment://N` 与 base64 转存后发上游）；**不支持 `asset://` 素材引用**，含 `asset://` 的请求不路由至 `maitoken`（专归 `newtoken_official`）。
3. **时长边界与 `seedance-2.0-mini` 特殊限制**：
   - `seedance-2.0-mini` 携带参考视频时上游硬性要求 `duration` 为 `5`–`15` 整数秒（传 `4` 秒返回 HTTP 400）；由于网关对省略 `duration` 的 Seedance 请求默认补 `4` 秒，`maitoken` 渠道闸门会拦截 `GeneratedSeconds < 5` 的含参考视频请求，调用方应显式传入 `5`–`15` 秒。
   - `seedance-2.6` 与 `seedance-2.6-flash` 无论是网关还是 MaiToken 上游均**不支持 `duration: -1`** 与 `ratio: "adaptive"` / `"auto"`。
   - 尽管 MaiToken 上游文档对 2.0 系列也描述了带参考视频的 `duration: -1`，但网关规范仅对 `seedance-2.5` / `seedance-2.5-flash` 开放 `-1`（`AutoDurationSeconds: 5`）；且因网关不按上游 `usage.billing_seconds` 二次调账，在 `maitoken` 渠道调用时推荐始终显式传入目标整数秒。
4. **`omni_reference_task_type` 限制**：
   - `seedance-2.0` / `2.0-fast` / `2.0-mini`：**不支持**该字段，传入即拒，适配器也不会向这三款上游模型发送该字段；需要通过参考视频控制运镜或动作时直接传 `reference_video` 即可。
   - `seedance-2.5`：支持 `auto`（默认，兼容旧客户端 `reference`）、`edit`（视频编辑，须至少 1 条 `reference_video`）与 `extend`（视频延长，须至少 1 条 `reference_video`）；与 `newtoken_official` 强制 `edit` 传 `duration: -1` + `adaptive` 不同，`maitoken` 放行 `2.5` / `2.5-flash` 的整数秒与固定画幅 `edit`。
   - `seedance-2.5-flash`：仅支持 `auto`（兼容 `reference`）与 `edit`；**不支持 `extend`**（在 `maitoken` 渠道传 `extend` 会被拦截 / 上游返回 400）。
   - `seedance-2.6` / `2.6-flash`：支持 `reference`（省略也可自动触发，需至少 1 份参考素材）、`edit`（需至少 1 条 `reference_video`）与 `extend`（需至少 1 条 `reference_video`）；均须配合 6 种固定画幅与 `4`–`30` 整数秒。
   - **延长（`extend`）返回值与计费语义**：`duration` 填写**新增续写秒数**（例如为 8 秒原片续写 4 秒时填 `4`），返回的成片仅包含新生成的续写片段并按新增秒数计费；如需完整拼接视频，由调用方自行将原片与续写片段合并。
5. **样片模式（仅 `seedance-2.5` 支持）**：
   - 第一步传 `"draft": true` 与 `"resolution": "480p"` 生成低成本样片；
   - 第二步通过顶层 `draft_task_id` 或 `content[]` 中的 `{"type":"draft_task","draft_task":{"id":"..."}}` 升级至 `1080p` 或 `4K`（发往上游为 `4k`）；注意此处必须填写 **MaiToken 上游样片任务 ID（`task_...`，而非网关返回的 `video_...` 任务 ID）**——适配器按原值透传，网关未实现 `video_...` 到上游任务 ID 的自动映射；
   - 升级请求**禁止混传 `omni_reference_task_type`**，适配器向上游发送干净的升级载荷（仅含 `model`、`draft_task_id` 或 `content[].draft_task`、`resolution` 及允许透传项，不发送 `text`、`duration`、`ratio`、`generate_audio`、`draft` 或 `omni_reference_task_type`），提示词、素材、画幅、时长与音频设置沿用原样片；每条样片仅可升级一次，有效期约 7 天，且必须使用同一 MaiToken 账号与 `sdj分组` API Key。按秒计费场景下，升级请求若省略 `duration`，网关不会自动反查原样片时长或按上游 `usage.billing_seconds` 调账，而是按 Seedance 默认 `4` 秒预扣；建议按秒计费时显式传入与原样片一致的秒数（仅用于网关计费预扣，不会发给上游）或使用按次计费。其余 6 款模型均不支持样片模式。
6. **请求体构造与提示词引用**：
   - 适配器统一通过标准 `content[]` 数组向 MaiToken 提交 `text`、`image_url`、`video_url`、`audio_url`、`draft_task`，并按需透传 `resolution`、`duration`、`ratio`、`generate_audio`、`omni_reference_task_type`、`draft`、`draft_task_id`；允许无文本提示词的场景（如纯首尾帧、参考或样片升级）不会塞入空 `text` 节点。
   - 提示词引用多素材时，同类素材按出现顺序从 `1` 开始编号（2.0 / 2.5 上游示例使用 `@图1`、`@视频1`、`@音频1`，2.6 / 2.6-flash 上游示例使用 `@video1`、`@video2`）。

## 计费参考与网关定价方案（方案 A）

### MaiToken 官方秒价参考（`sdj-2.6` / `sdj-2.6-flash`）

MaiToken `sdj分组` 所有模型均**仅按实际输出秒数结算**（参考视频本身时长不计入计费秒数），按是否携带参考视频区分两档秒价；任务失败由上游自动全额退还预扣额度，可在上游响应 `usage.billing_seconds` 核对结算秒数：

| 上游模型 | 分辨率 | 不带参考视频（¥/秒） | 带参考视频（¥/秒） |
| --- | --- | ---: | ---: |
| `sdj-2.6` | `720p` | ¥0.338 / 秒 | ¥0.494 / 秒 |
| `sdj-2.6` | `1080p` | ¥1.235 / 秒 | ¥2.47 / 秒 |
| `sdj-2.6` | `4k`（网关 `4K`） | ¥1.95 / 秒 | ¥3.90 / 秒 |
| `sdj-2.6-flash` | `720p` | ¥0.078 / 秒 | ¥0.156 / 秒 |
| `sdj-2.6-flash` | `1080p` | ¥0.351 / 秒 | ¥0.689 / 秒 |

> `sdj-2.0`、`sdj-2.0-fast`、`sdj-2.0-mini`、`sdj-2.5` 与 `sdj-2.5-flash` 的实时各档单价以 MaiToken 控制台「模型广场」为准，同样遵循「仅按实际输出秒数 ×（不含/含参考视频）对应档位单价」结算规则。

### 网关定价架构（方案 A：通道单价配置，零数据库迁移）

本次接入采用 **方案 A（零数据库迁移）**，沿用既有 Seedance 通道定价表结构，不新增「含/不含参考视频」双单价列：

- Agent 模型价格表（`agent_model_prices`）与普通视频分组定价规则（`video_group_pricing_rules`）继续按 `(model, video_channel_id, resolution)` 维护单一 `unit_price` 与 `billing_unit: "second" | "request"`。
- **计费口径**：Agent 分组按秒计费仅计生成时长（`referenceMultiplier = 0`）；普通视频分组按秒计费保留「生成时长 + 参考视频时长」口径；按次计费每个任务收一次费用，参考视频不加价。网关不依据上游响应的 `usage.billing_seconds` 做事后多退少补，最终失败按扣款快照自动全额退款。
- **运营定价建议**：因上游在 `sdj-2.6` / `sdj-2.6-flash` 上对带参考视频的 `1080p` / `4k` / `720p` 存在约 1.46×–2× 的价差，运营为对应 `video_channel` 定价时应结合业务中含参考视频的请求占比设置覆盖成本的单价（或按业务场景拆分独立视频通道分别定价）。

## 上游协议：鉴权、接口路径、轮询与产物回捞

| 项目 | 约定 |
| --- | --- |
| 默认 Base URL | `https://api.mai-token.com` |
| 默认 API Path | `/v1/videos` |
| 上游鉴权 | `Authorization: Bearer $API_KEY`（须为 MaiToken 控制台绑定 `sdj分组` 的 API Key） |
| 创建任务 | 统一严格使用推荐接口 `POST /v1/videos`（Seedance 全系 7 款模型及 HappyWan 一致，**不走**兼容入口 `/v1/video/generations` 或 `/api/v3/contents/generations/tasks`；异步返回 `task_id` / `id`，下游幂等由网关入口 `Idempotency-Key` 保障） |
| 轮询查询 | 统一严格使用推荐接口 `GET /v1/videos/{task_id}`（**不走** `/v1/video/generations/{task_id}`、`/api/v3/contents/generations/tasks/{task_id}` 或 `/v1/tasks/{task_id}`） |
| 轮询参数 | 默认间隔 `5000 ms`（5 秒）；最大连续轮询失败容错 `12` 次；默认超时 `15 分钟`（可在账号配置调整） |
| 状态映射 | `queued` → `queued`；`in_progress`（含进度 `95%` 结算中态）→ `processing`（继续轮询）；`completed` / `succeeded` → `completed`；`failed` → `failed`（触发退款） |
| 产物 URL 回捞 | 优先读取顶层 `video_url`，次选 `metadata.url`（规避短效可选即梦原片直链 `jm_video_url`）；回捞下载**不携带**上游 `Authorization` 头，防止泄露上游 Key 或触发 302 跨域鉴权失败，随后进入平台统一产物存储与清理流程 |
| 错误与脱敏 | `400` 多为分辨率/时长/画幅/素材/模式参数越界；`401`/`403` 核查 Key 有效性、`sdj分组` 绑定与模型白名单；`402` 上游余额不足支持故障转移换号；`429` 限流。网关返回下游的错误消息会自动脱敏 `maitoken`、`mai-token`、`api.mai-token.com` 等上游标识 |

## 后台账号与定价上线步骤

无需执行数据库迁移，按以下步骤即可在管理后台完成接入与发布：

1. **规划视频通道（可选）**：在管理后台「视频通道」（`/api/v1/admin/video-channels`）新建或复用目标通道（例如为 MaiToken 线路或 `seedance-2.6` 系列建立独立通道 UUID）。
2. **新增或编辑视频账号**：在管理后台账号管理新增或编辑视频 API Key 账号，上游平台选择 **`maitoken`**（默认 Base URL `https://api.mai-token.com`，API Path `/v1/videos`），填入 MaiToken `sdj分组` 的 API Key。
3. **勾选模型与确认映射**：勾选需要开放的 Seedance 模型（`seedance-2.0`、`seedance-2.0-fast`、`seedance-2.0-mini`、`seedance-2.5`、`seedance-2.5-flash`、`seedance-2.6`、`seedance-2.6-flash`）。默认模型映射会填入对应的 `sdj-*` 名称；仅在 MaiToken 账号使用非默认公开名时在 `credentials.model_mapping` 中覆写。
4. **收敛档位与能力**：按该上游 Key 实际权限勾选分辨率（含 `seedance-2.5` 的 `4K`、`seedance-2.6` 的 `720p` / `1080p` / `4K`、`seedance-2.6-flash` 的 `720p` / `1080p`）、时长区间与参考素材上限；若承接 20–30 秒 `1080p` / `4K` 长视频，建议适当调大 `poll_timeout_ms`。
5. **绑定通道与配置定价**：
   - 在账号的 `extra.video_model_channels` 中将对应 Seedance 模型绑定到目标通道（留空则落入默认通道 `""`）。
   - 关联目标分组并配置各 `(model, video_channel_id, resolution)` 的单价与计费单位（Agent 分组在 Yingzo Agent 模型价格表中配置，普通视频分组在分组视频定价规则中配置）。
   - `seedance-2.6` 与 `seedance-2.6-flash` 配置启用价格后，官网模型广场（`yingzo-web`）会自动按通道渲染价格卡片，无需修改官网源码。
6. **上线前实测验收**：使用真实 MaiToken `sdj分组` API Key 验证文生视频、首尾帧、多模态参考、视频编辑（`edit`）、视频延长（`extend`）、`seedance-2.5` 4K / 样片升级及失败退款账单。开发单测使用模拟上游，不能替代真实账号权限与扣费验收。

参考来源：MaiToken `sdj分组` 官方接口文档（`sdj-2.0`、`sdj-2.0-fast`、`sdj-2.0-mini`、`sdj-2.5`、`sdj-2.5-flash`、`sdj-2.6`、`sdj-2.6-flash`）。核对日期：2026-12-19。
