export default {
  "createTitle": "添加 Seedream 图片账户",
  "editTitle": "编辑 Seedream 图片账户",
  "provider": "上游渠道",
  "providers": {
    "apimart_seedream": "APIMart（api.apimart.ai）",
    "maitoken_seedream": "MaiToken（api.mai-token.com）"
  },
  "scope": "5.0 Pro / Flash、5.5 · 文生图、多参考图、交互编辑、透明背景与图层拆分",
  "maitokenScope": "5.0 Pro / Flash、5.5 · 走 /v1/images/tasks 异步任务接口，支持文生图、公网 URL 多参考图编辑与原生图层拆分（5.5 支持最多 30 层）",
  "pricingHint": "请在 Yingzo Agent 图片计费中为所需模型配置并启用 1.5K 和 2K 单价。1K 与 1.5K 使用同一单价。",
  "billingHint": "Seedream：1K 与 1.5K 同价；输出按总像素计入 1.5K 或 2K 档。5.0 默认首张参考图免费，超额单价留空或 0 表示免费。拆图按输出上限和两个档位中较高单价预扣，完成后按实际输出结算并退还差额。",
  "layerBillingHint": "拆图计费：复用右侧 1.5K / 2K 单价，按每张输出的实际像素分档累加（含底图）；参考图超额费每次任务只计一次。",
  "layerBillingHint55": "5.5 默认每张参考图计费，请配置参考图单价。拆图默认按 30 张预扣，可指定 2–100 张（含底图），按实际像素结算。"
}
