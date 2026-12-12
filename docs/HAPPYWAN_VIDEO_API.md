# HappyWan 下游对接文档

下游继续使用平台域名、平台 API Key 和统一视频异步接口，无需持有上游 Key，也无需调用上游原生路径。当前支持 **NewToken 官方协议（`newtoken_official`）**、**xingapi（`xingguang`）** 与 **MaiToken（`maitoken`）** 三个上游渠道，由网关按请求能力自动调度。

## 接口与参数

| 项目 | 约定 |
| --- | --- |
| 创建 | `POST /v1/videos` |
| 查询 | `GET /v1/videos/{id}`，`id` 使用创建响应的平台任务 ID |
| 鉴权 | `Authorization: Bearer $API_KEY` |
| `model` | `happywan` |
| `duration` | 必填，2–45 的整数秒；不支持 `-1` 自动时长 |
| `resolution` | `480p`、`720p`、`1080p`，省略时按 `720p` 提交 |
| `ratio` | `16:9`、`9:16`、`4:3`、`3:4`、`1:1`、`21:9`，默认 `16:9`；兼容 `aspect_ratio`、`aspectRatio`；携带参考视频时支持 `adaptive`（由 `maitoken` 渠道承接）；不支持 `auto` |
| `prompt` | 所有模式必填；兼容 `content` 内的 `text` 项，顶层非空 `prompt` 优先 |
| `generate_audio` | 可选布尔值；显式传入时透传给上游，省略时由上游默认生成原生音视频 |
| `ability_code` | 通常省略，由素材角色推断；`video_text_to_video`、`video_reference_to_video` 支持三渠道调度（`maitoken` 仅接受 4–45 秒），`video_image_to_video`（首帧）与 `video_start_end_to_video`（首尾帧）由 `newtoken_official` / `maitoken` 渠道承接 |

统一素材格式：

| 用途 | `type` | `role` | URL 字段 | 数量与约束 |
| --- | --- | --- | --- | --- |
| 首帧 | `image_url` | `first_frame` | `image_url.url` | 恰好 1 张（经 `newtoken_official` / `maitoken` 路由，不能与参考视频/参考音频混用） |
| 尾帧 | `image_url` | `last_frame` | `image_url.url` | 0–1 张，必须同时有首帧（经 `newtoken_official` / `maitoken` 路由） |
| 参考图片 | `image_url` | `reference_image` | `image_url.url` | 0–50 张（单张 ≤ 30 MB，宽高 240–8000 px，宽高比不超过 8:1） |
| 参考视频 | `video_url` | `reference_video`（可省略） | `video_url.url` | 0–10 段，单段 2–45 秒，合计不超过 45 秒，单文件 ≤ 200 MiB |
| 参考音频 | `audio_url` | `reference_audio`（可省略） | `audio_url.url` | 0–10 段，合计不超过 45 秒，单文件 ≤ 15 MB，必须搭配参考图片或参考视频 |

不传素材即文生视频；参考素材合计最多 70 个。实际参考素材的类型、数量与模式仍受上游账号分组权限与账号级 `video_model_capabilities` 约束。

推荐传入公网可访问的 HTTP(S) URL；也支持平台素材上传、`attachment://N` multipart 引用和内联 base64 data URI，复用统一素材处理流程。

## 参考生视频示例

```bash
curl "$BASE_URL/v1/videos" \
  -H "Authorization: Bearer $API_KEY" \
  -H 'Content-Type: application/json' \
  -H 'Idempotency-Key: happywan-reference-unique-001' \
  -d '{
    "model": "happywan",
    "prompt": "以第一张图片为人物参考，动作跟随参考视频，节奏贴合参考音频，雨夜霓虹街景，镜头平稳跟拍",
    "duration": 15,
    "resolution": "1080p",
    "ratio": "16:9",
    "generate_audio": true,
    "content": [
      {"type":"image_url","role":"reference_image","image_url":{"url":"https://cdn.example.com/person.jpg"}},
      {"type":"video_url","role":"reference_video","video_url":{"url":"https://cdn.example.com/motion.mp4"}},
      {"type":"audio_url","role":"reference_audio","audio_url":{"url":"https://cdn.example.com/voice.mp3"}}
    ]
  }'
```

## 上游渠道协议差异

| 上游渠道 | 端点 | 默认模型名 | 请求体与结果回捞 |
| --- | --- | --- | --- |
| **NewToken 官方协议** (`newtoken_official`) | `POST/GET /api/v3/contents/generations/tasks` | `happywan`（可经 `model_mapping` 改为 `happywan-prime`） | 使用 Doubao 内容生成任务协议（`content` 数组含 `text`/`image_url`/`video_url`/`audio_url`，显式传 `resolution`、`duration`、`ratio`）；轮询 `succeeded` 后直接读取 `content.video_url`（无鉴权直链） |
| **xingapi** (`xingguang`) | `POST /v1/videos/generations`，`GET /v1/videos/{task_id}`，`GET /v1/videos/{task_id}/content` | `happywan`（可经 `model_mapping` 覆写） | 映射为顶层 `images`/`videos`/`audios` 字符串数组（仅文生与参考生视频）；完整保留 `videoprep_` 前缀任务号，完成后带上游 Key 从 `/content` 回捞（302 跨域跳转自动剥离鉴权头） |
| **MaiToken** (`maitoken`) | `POST /v1/videos`，`GET /v1/videos/{task_id}` | `happywan`（可经 `model_mapping` 覆写） | 使用标准 `content` 数组（`text`/`image_url`/`video_url`/`audio_url`，含首帧/首尾帧与全模态参考）、支持 4–45 秒、`omni_reference_task_type`（`auto`/`reference`/`edit`/`extend`）、参考视频 `ratio=adaptive`、`generate_audio`/`seed`/`watermark`；完成后读取持久 CDN 链接 `video_url`（不带上游 Key） |

## 任务查询、失败与幂等

创建成功返回 HTTP 200 和统一任务对象；状态沿用 `queued`、`processing`、`completed`、`failed`、`cancelled`。

重试同一创建请求应复用 `Idempotency-Key` 和相同请求体；新生成任务使用新 Key。参数不合法返回 HTTP 400，包含 `invalid_video_model`、`invalid_video_duration`、`invalid_video_resolution`、`invalid_video_ability`、`invalid_video_content`、`invalid_video_prompt` 或 `invalid_video_ratio`。

## 计费与上线配置

沿用现有视频按秒计费：生成时长 × 所选分辨率每秒单价，参考视频时长同样计入计费秒数；参考图片与参考音频不额外收费。实际价格由运营按分辨率（`480p` / `720p` / `1080p`）配置，本次不预设价格。

1. 后台新增或编辑视频 API Key 账号：
   - **NewToken 官方协议**：选择 **`newtoken_official`**（默认 `https://newtoken.club`，API Path `/api/v3/contents/generations/tasks`），勾选 `happywan`。需调用优速版时在 `model_mapping` 填写 `{"happywan":"happywan-prime"}`。
   - **xingapi**：选择 **`xingguang`**（默认 `https://xingapi.top`，API Path `/v1/videos`），勾选 `happywan`；如星光模型广场公开名不同，通过 `model_mapping` 覆写。
   - **MaiToken**：选择 **`maitoken`**（默认 `https://api.mai-token.com`，API Path `/v1/videos`），勾选 `happywan`；渠道硬约束 4–45 秒（2–3 秒自动调度到其他渠道）。
2. 按账号实际权限勾选允许的分辨率（`480p` / `720p` / `1080p`）、时长（2–45 秒）与参考素材上限；若某 `newtoken_official` 账号未开通首尾帧，可在账号级能力里关闭对应模式。长视频（30–45 秒 1080p）排队较久时可调大 `poll_timeout_ms`。
3. 关联目标分组并配置 `happywan` 对应分辨率的每秒单价（普通视频分组配 `video_pricing_rules`，Agent 分组在模型表配置）。无需数据库迁移。
4. 上线前使用真实上游账号分别验证文生视频、多模态参考生视频、长时长生成与实际账单扣费。开发测试采用模拟上游，不代表已验证真实账号权限或实际计费。

参考来源：阿里云百炼 HappyWan 官方文档、[NewToken HappyWan API](https://doc.newtoken.club/api-docs/happywan.html) 与 XingAPI（`https://xingapi.top/custom/api-docs`）图片与视频对接文档。核对日期：2026-12-08。
