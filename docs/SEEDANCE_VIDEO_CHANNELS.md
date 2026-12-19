# Seedance 视频通道

每个视频账号通过 `extra.video_model_channels` 将 Seedance 模型绑定到一个通道 ID。未配置的模型使用空字符串 ID 的默认通道。默认通道可以修改名称、启停和定价；将账号改绑到新通道不会自动复制默认价格。

## 管理

- `GET /api/v1/admin/video-channels`：列出通道。
- `POST /api/v1/admin/video-channels`：提交 `{ "name": "官转", "enabled": true }`，创建稳定 UUID。
- `PUT /api/v1/admin/video-channels`：提交 `{ "id": "…", "name": "…", "enabled": true }` 修改通道；默认通道的 `id` 为 `""`。
- 视频账号绑定示例：`extra.video_model_channels = { "seedance-2.0": "通道 UUID" }`。
- Agent 模型价格增加 `video_channel_id`，唯一键为模型、通道、分辨率。Seedance 支持 `billing_unit: "second" | "request"`，同模型同通道的各档位使用同一计费单位。
- 普通视频分组价格同样增加 `video_channel_id`、`billing_unit` 和 `credits_per_request`。

## 客户端契约

`seedance-2.5-flash` 与标准版 `seedance-2.5` 分别配置账号模型、通道和价格。勾选 Flash 后，`newtoken_official` 默认发送 `doubao-seedance-2-5-flash-261115`，XingAPI（`xingguang`）默认发送 `seedance2.5-flash-M`，MaiToken（`maitoken`）默认发送 `sdj-2.5-flash`。可在账号中通过 `credentials.model_mapping` 覆盖上述默认 ID；其中 `maitoken` 与 `newtoken_official` 保持独立的 `seedance-2.5-flash` 协议校验，不将其改写为标准版 `seedance-2.5`。其他兼容标准 2.5 的适配器复用既有协议，例如在账号中设置 `credentials.model_mapping = { "seedance-2.5-flash": "供应商提供的 Flash ID" }`；未配置独立 ID 时不使用标准版 ID 或通配映射。Flash 输出为 `480p`、`720p`，时长 `4`–`30` 秒；账号和适配器仍可收紧素材与输出限制。

标准版 `seedance-2.5` 的 `4K` 仅路由到 `newtoken_official` 与 `maitoken`，不路由到旧版 `newtoken` 的 `/v1/videos` 或其他未开通 4K 的渠道。确认对应密钥分组支持 4K 后，再勾选账号档位并配置对应通道价格；网关发给上游的分辨率值为小写 `4k`。

### Seedance 2.6 与 2.6 Flash 模型规格

`seedance-2.6` 与 `seedance-2.6-flash` 沿用 `seedance-` 前缀规则，自动纳入视频通道隔离、按秒/按次计费、Agent 模型目录与官网模型广场多通道展示，无需数据库迁移。两款模型均由 `maitoken` 适配器默认映射至 `sdj-2.6` 与 `sdj-2.6-flash`（可在账号 `credentials.model_mapping` 中覆写）：

| 规格项 | `seedance-2.6` | `seedance-2.6-flash` |
| --- | --- | --- |
| 默认上游模型（`maitoken`） | `sdj-2.6` | `sdj-2.6-flash` |
| 支持分辨率 | `720p`（默认）、`1080p`、`4K`（上游发 `4k`；**不支持 `480p` / `2K`**） | `720p`（默认）、`1080p`（**不支持 `480p` / `4K`**） |
| 支持时长 | `4`–`30` 整数秒（**不支持 `-1` 自动时长**） | `4`–`30` 整数秒（**不支持 `-1` 自动时长**） |
| 支持画幅（`ratio`） | 仅 6 种固定画幅：`16:9`、`4:3`、`1:1`、`3:4`、`9:16`、`21:9`（**不支持 `adaptive` / `auto`**） | 同左，仅 6 种固定画幅（**不支持 `adaptive` / `auto`**） |
| 参考素材上限（图 / 视 / 音 / 总数） | 30 / 10 / 10 / 50 | 10 / 5 / 5 / 20 |
| 参考视频与音频约束 | 参考视频支持 MP4/MOV，单段 `2`–`30` 秒、合计 ≤ `30` 秒、单文件 ≤ `200 MiB`；参考音频必须搭配参考图或参考视频 | 同左 |
| 首帧 / 首尾帧 | 支持单首帧与首尾帧（各限 1 张）；传尾帧必须同时传首帧，且首尾帧不可与参考素材混传 | 同左 |
| 参考 / 编辑 / 延长（`omni_reference_task_type`） | 支持 `reference`（省略自动触发，需至少 1 份参考素材）、`edit`（需参考视频）、`extend`（需参考视频，`duration` 填新增续写秒数且仅返回新增片段） | 同左 |
| 样片模式（`draft` / `draft_task`） | 不支持 | 不支持 |

### MaiToken 渠道覆盖与能力差异

`maitoken` 上游适配器已支持 Seedance 2.0 / 2.5 / 2.6 全系 7 款模型（`seedance-2.0`、`seedance-2.0-fast`、`seedance-2.0-mini`、`seedance-2.5`、`seedance-2.5-flash`、`seedance-2.6`、`seedance-2.6-flash`），默认映射为同版本 `sdj-*` 模型名；对 Seedance 全系及 HappyWan 统一严格使用 MaiToken 推荐接口 `POST /v1/videos`（创建）与 `GET /v1/videos/{task_id}`（轮询），不走兼容入口 `/v1/video/generations`、`/api/v3/contents/generations/tasks` 或 `/v1/tasks/{task_id}`。与其他 Seedance 上游渠道的主要差异如下：

- **不支持 `asset://` 素材引用**：`maitoken` 仅接受公网可匿名访问的 HTTP(S) 直链（网关自动承接上传与转存）；携带 `asset://` 的请求不路由至 `maitoken`，仍由 `newtoken_official` 处理。
- **`seedance-2.5` 4K 与样片模式**：`maitoken` 支持 `seedance-2.5` 的 `4K` 档位、`omni_reference_task_type`（`auto` / 兼容 `reference` / `edit` / `extend`）以及 `draft: true`（`480p` 样片）与 `draft_task_id` / `content[].draft_task`（升 `1080p` / `4K`；升级时禁止混传 `omni_reference_task_type`）。
- **`seedance-2.5-flash` 延长限制**：`maitoken` 仅支持 `auto`（兼容 `reference`）与 `edit`，**不支持 `extend`**；需要 `seedance-2.5-flash` 视频延长时需由支持该能力的渠道承接。
- **`seedance-2.0` 系列边界**：`seedance-2.0` / `2.0-fast` / `2.0-mini` 在 `maitoken` 上均**不支持 `omni_reference_task_type` 与 `draft`**；其中 `seedance-2.0-mini` 携带参考视频时必须传 `5`–`15` 秒（传 `4` 秒会被渠道闸门拒绝）。
- **编辑/延长参数渠道分流**：`newtoken_official` 仍要求 `seedance-2.5` 的 `edit` 传 `duration: -1` + `ratio: "adaptive"`、`extend` 传 `ratio: "adaptive"`；`maitoken` 则允许 `2.5` / `2.5-flash` 的 `edit` 传整数秒与固定画幅，且 `2.6` / `2.6-flash` 的 `edit` / `extend` 必须使用 6 种固定画幅与 `4`–`30` 整数秒。

完整的 MaiToken 上游映射、能力矩阵、官方参考秒价与后台上线步骤见 [MAITOKEN_SEEDANCE_VIDEO_ADAPTER.md](./MAITOKEN_SEEDANCE_VIDEO_ADAPTER.md)。

Agent 模型目录的 `capabilities.video_channels` 返回已启用、有账号且有可用价格的通道，包括稳定 ID、名称、价格、分辨率及 `durations_by_resolution`。切换通道后应重新验证参数和获取报价。

估价请求的 `request` 和正式 `POST /v1/videos` 请求均传 `video_channel_id`。不传或传空字符串只选择默认通道，不自动寻找其他通道。

正式请求可携带 `expected_unit_price` 和 `expected_billing_unit`。应使用刚确认报价的单价和单位；若提交时价格已变化，API 在扣款和提交上游前返回 `video_price_changed`，客户端应重新报价并让用户确认。

`GET /api/v1/agent/pricing?video_channels=1` 返回带通道 ID 的全部可用价格。不带该参数时只返回默认通道的视频价格，兼容旧版按模型查价的客户端。

## 收费与调度约束

- 按秒：Agent Seedance 沿用只计生成时长的规则；普通视频分组保留原有生成与参考时长计费行为。
- 按次：每个生成任务一次费用，参考视频不增加费用，仍执行时长与素材能力校验。
- 缺价、通道停用或没有匹配账号均拒绝请求。价格不能回退到其他通道。
- 首次选号与重试均按请求固定的通道 ID 过滤，再按能力和账号优先级选取；同优先级轮转。沿用最多三个账号的重试预算。
- 自动换号不重复扣费；最终失败按任务快照退款。任务保存通道 ID、计费单位、单价和原扣款金额。
- 旧任务和旧价格迁入默认通道；迁移不会改动历史扣款或将旧价格传播给新通道。

部署顺序：先发布 API 与管理端（执行 266 迁移），配置账号通道与价格，再发布支持通道选择的 Yingzo 客户端。
