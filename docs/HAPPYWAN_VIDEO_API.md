# HappyWan 下游对接文档

下游继续使用平台域名、平台 API Key 和统一视频异步接口，无需持有 xingapi Key，也无需调用上游原生路径。

## 接口与参数

| 项目 | 约定 |
| --- | --- |
| 创建 | `POST /v1/videos` |
| 查询 | `GET /v1/videos/{id}`，`id` 使用创建响应的平台任务 ID |
| 鉴权 | `Authorization: Bearer $API_KEY` |
| `model` | `happywan` |
| `duration` | 必填，2–45 的整数秒；不支持 `-1` 自动时长 |
| `resolution` | `480p`、`720p`、`1080p`，省略时按 `720p` 提交 |
| `ratio` | `16:9`、`9:16`、`4:3`、`3:4`、`1:1`、`21:9`，默认 `16:9`；兼容 `aspect_ratio`、`aspectRatio`；不支持 `auto` |
| `prompt` | 所有模式必填；兼容 `content` 内的 `text` 项，顶层非空 `prompt` 优先 |
| `generate_audio` | 可选布尔值；显式传入时透传给上游，省略时由上游默认生成原生音视频 |
| `ability_code` | 当前通过 xingapi 渠道支持文生视频（`video_text_to_video`）与参考生视频（`video_reference_to_video`）；单图或多图参考请使用 `reference_image` 角色 |

统一素材格式：

| 用途 | `type` | `role` | URL 字段 | 数量与约束 |
| --- | --- | --- | --- | --- |
| 参考图片 | `image_url` | `reference_image` | `image_url.url` | 0–50 张（单张 ≤ 30 MB，宽高 240–8000 px，宽高比不超过 8:1） |
| 参考视频 | `video_url` | `reference_video`（可省略） | `video_url.url` | 0–10 段，单段 2–45 秒，合计不超过 45 秒，单文件 ≤ 200 MiB |
| 参考音频 | `audio_url` | `reference_audio`（可省略） | `audio_url.url` | 0–10 段，合计不超过 45 秒，单文件 ≤ 15 MB，必须搭配参考图片或参考视频 |

不传素材即文生视频；参考素材合计最多 70 个，按传入顺序映射为上游 `images`、`videos`、`audios` 字符串数组。当前 xingapi 统一视频协议不提供独立的首帧/尾帧字段，因此 `video_image_to_video` 与 `video_start_end_to_video` 不经该适配器路由，Agent 模型目录显式下发 `reference_modes: ["reference"]`。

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

## 任务查询、失败与幂等

创建成功返回 HTTP 200 和统一任务对象；状态沿用 `queued`、`processing`、`completed`、`failed`、`cancelled`。网关内部向 `POST /v1/videos/generations` 创建任务，完整保留上游返回的任务号（含 `videoprep_` 前缀），轮询 `GET /v1/videos/{task_id}`，并在完成后携带上游 Key 从 `GET /v1/videos/{task_id}/content` 回捞成片转存（302 跨域跳转时自动剥离上游鉴权头）。

重试同一创建请求应复用 `Idempotency-Key` 和相同请求体；新生成任务使用新 Key。参数不合法返回 HTTP 400，包含 `invalid_video_model`、`invalid_video_duration`、`invalid_video_resolution`、`invalid_video_ability`、`invalid_video_content`、`invalid_video_prompt` 或 `invalid_video_ratio`。

## 计费与上线配置

沿用现有视频按秒计费：生成时长 × 所选分辨率每秒单价，参考视频时长同样计入计费秒数；参考图片与参考音频不额外收费。实际价格由运营按分辨率（`480p` / `720p` / `1080p`）配置，本次不预设价格。

1. 后台新增或编辑视频 API Key 账号，选择 **xingguang**（`https://xingapi.top`，API Path `/v1/videos`），填写对应分组的 xingapi Key。
2. 勾选模型 `happywan`，默认上游模型名为 `happywan`。如星光模型广场的公开名不同（例如优速版 `happywan-prime` 或带后缀公开名），在账号的 `model_mapping` 中配置 `{"happywan":"<星光公开模型名>"}` 即可原样下发。
3. 按账号实际权限勾选允许的分辨率（`480p` / `720p` / `1080p`）、时长（2–45 秒）与参考素材上限；长视频（如 30–45 秒 1080p）排队较久时可在账号配置中调大 `poll_timeout_ms`。
4. 关联目标分组并配置 `happywan` 对应分辨率的每秒单价（普通视频分组配 `video_pricing_rules`，Agent 分组在模型表配置）。无需数据库迁移。
5. 上线前使用真实 xingapi 账号分别验证文生视频、多模态参考生视频、长时长生成与实际账单扣费。开发测试采用模拟上游，不代表已验证真实账号权限或实际计费。

参考来源：阿里云百炼 HappyWan 官方文档与 XingAPI（`https://xingapi.top/custom/api-docs`）图片与视频对接文档。核对日期：2026-12-08。
