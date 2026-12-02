# magi-2 下游对接文档

下游继续使用平台域名、平台 API Key 和统一视频异步接口，无需持有 secure-skill Key，也无需调用上游原生路径。

## 接口与参数

| 项目 | 约定 |
| --- | --- |
| 创建 | `POST /v1/videos` |
| 查询 | `GET /v1/videos/{id}`，`id` 使用创建响应的平台任务 ID |
| 鉴权 | `Authorization: Bearer $API_KEY` |
| `model` | `magi-2` |
| `duration` | 必填，5–30 的整数秒；不支持 `-1` 自动时长 |
| `resolution` | 仅 `1080p`，省略时按 `1080p` 提交 |
| `ratio` | `16:9`、`9:16`、`4:3`、`3:4`、`1:1`、`21:9`，默认 `16:9`；兼容 `aspect_ratio`、`aspectRatio`；不支持 `auto` |
| `prompt` | 所有模式必填；兼容 `content` 内的 `text` 项，顶层非空 `prompt` 优先 |
| `ability_code` | 通常省略，由素材角色推断；可显式指定 `video_text_to_video`、`video_image_to_video`、`video_start_end_to_video` 或 `video_reference_to_video` |

上游要求 `resolution`、`duration`、`ratio` 三项都显式传入，网关总是写全后再提交，因此下游省略的分辨率和画幅会以上表默认值发送给上游。

统一素材格式：

| 用途 | `type` | `role` | URL 字段 | 数量 |
| --- | --- | --- | --- | --- |
| 首帧 | `image_url` | `first_frame` | `image_url.url` | 恰好 1 张 |
| 尾帧 | `image_url` | `last_frame` | `image_url.url` | 0–1 张，必须同时有首帧 |
| 参考图片 | `image_url` | `reference_image` | `image_url.url` | 0–10 张 |
| 参考视频 | `video_url` | `reference_video`（可省略） | `video_url.url` | 0–5 段，单段与合计都不超过 30 秒 |
| 参考音频 | `audio_url` | `reference_audio`（可省略） | `audio_url.url` | 0–5 段，必须搭配参考图片或参考视频 |

不传素材即文生视频。首帧、尾帧不能与参考图片、参考视频、参考音频混用；参考素材合计最多 20 条。素材顺序原样保留，可在提示词中使用“参考图1”“参考视频1”“参考音频1”等编号。

推荐传入公网可访问的 HTTP(S) URL；也支持现有平台素材上传、`attachment://N` multipart 引用和内联 base64 data URI，复用统一素材处理流程。上游只接受服务端能直接下载的公网 HTTP(S) 地址，签名链接过期后任务会失败；参考视频和参考音频建议不少于 2 秒。

## 参考生视频示例

```bash
curl "$BASE_URL/v1/videos" \
  -H "Authorization: Bearer $API_KEY" \
  -H 'Content-Type: application/json' \
  -H 'Idempotency-Key: magi-reference-unique-001' \
  -d '{
    "model": "magi-2",
    "prompt": "保持参考图1中的人物外观，动作跟随参考视频1，节奏跟随参考音频1，镜头缓慢推进，无文字",
    "duration": 5,
    "resolution": "1080p",
    "ratio": "16:9",
    "content": [
      {"type":"image_url","role":"reference_image","image_url":{"url":"https://cdn.example.com/person.png"}},
      {"type":"video_url","role":"reference_video","video_url":{"url":"https://cdn.example.com/motion.mp4"}},
      {"type":"audio_url","role":"reference_audio","audio_url":{"url":"https://cdn.example.com/beat.mp3"}}
    ]
  }'
```

## 首尾帧示例

```bash
curl "$BASE_URL/v1/videos" \
  -H "Authorization: Bearer $API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{
    "model": "magi-2",
    "prompt": "人物起身走到窗边，镜头跟随，最后停在尾帧构图，无文字",
    "duration": 8,
    "ratio": "16:9",
    "content": [
      {"type":"image_url","role":"first_frame","image_url":{"url":"https://cdn.example.com/start.png"}},
      {"type":"image_url","role":"last_frame","image_url":{"url":"https://cdn.example.com/end.png"}}
    ]
  }'
```

只固定开头时去掉 `last_frame` 一项。首尾帧是否可用以上游分组开通为准；上游分组不支持时任务创建失败，不会改按参考图生成。

## 任务查询、失败与幂等

创建成功返回 HTTP 200 和统一任务对象；建议每 10 秒查询一次，上游进度可能长时间停在 0。状态沿用 `queued`、`processing`、`completed`、`failed`、`cancelled`；完成后读取 `video_url` 和 `completed_at`，失败读取 `error.code`、`error.message` 和 `refund_status`。

重试同一创建请求应复用 `Idempotency-Key` 和相同请求体；新生成任务使用新 Key。参数不合法返回 HTTP 400，包含 `invalid_video_model`、`invalid_video_duration`、`invalid_video_resolution`、`invalid_video_ability`、`invalid_video_content`、`invalid_video_prompt` 或 `invalid_video_ratio`。

## 计费与上线配置

沿用现有视频按秒计费：生成时长 × 1080p 每秒单价，参考视频时长同样计入计费秒数；参考图片、参考音频不额外收费。普通视频分组再应用分组倍率；Agent 分组使用配置的最终单价。实际价格由运营配置，本次不预设价格。

1. 后台新增/编辑视频 API Key 账号，选择 **secure-skill**，填写 secure-skill Key。默认 Base URL 为 `https://token.secure-skill.com`，API Path 为 `/v1/videos`。
2. 选择模型 `magi-2`，默认映射上游 `magi-2`。需要使用上游 `magi-2-times` 时，在 `credentials.model_mapping` 中设置 `{"magi-2":"magi-2-times"}`；两个上游模型的请求字段相同。
3. 关联目标分组，按账号实际权限勾选 `1080p` 与 5–30 秒时长，可继续收窄参考素材数量与能力（例如上游分组未开通首尾帧时关闭首尾帧）。
4. 普通视频分组按模型、分辨率配置 `video_pricing_rules` 的 `credits_per_second`；Agent 分组在模型表格按分辨率配置每秒价格。无需数据库迁移。
5. 本模型不使用 Seedance 专属通道，`video_channel_id` 省略或传空字符串。默认轮询间隔 10 秒、总等待 30 分钟，连续 12 次查询失败才判定失败，可沿用账号超时配置覆盖。
6. 上线前使用真实 secure-skill 账号分别验证文生、首尾帧、多参考素材与实际价格。开发测试采用模拟上游，不代表已验证真实账号权限、生成质量或实际扣费。

网关内部将统一素材转换为上游的 `media` 数组（`reference_image`、`reference_video`、`reference_audio`）以及顶层 `first_frame_url`、`last_frame_url`。成片地址是上游图床的公开直链，回捞时不携带上游 Key。

官方来源：[magi-2 视频生成 API](https://token.secure-skill.com/docs#magi-2-video)。核对日期：2026-12-02。
