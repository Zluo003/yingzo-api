export default {
  "createTitle": "Add Seedream image account",
  "editTitle": "Edit Seedream image account",
  "provider": "Upstream provider",
  "providers": {
    "apimart_seedream": "APIMart (api.apimart.ai)",
    "maitoken_seedream": "MaiToken (api.mai-token.com)"
  },
  "scope": "5.0 Pro / Flash and 5.5 · Text-to-image, references, interactive edits, transparency and layers",
  "maitokenScope": "5.0 Pro / Flash and 5.5 · Async /v1/images/tasks API for text-to-image, public-URL multi-image editing, and native layer decomposition (up to 30 layers on 5.5)",
  "pricingHint": "Configure and enable 1.5K and 2K prices for each model in Yingzo Agent image pricing. 1K and 1.5K share the same price.",
  "billingHint": "Seedream: 1K and 1.5K share a price; each output is billed by pixel area at the 1.5K or 2K tier. For 5.0, one reference is free by default; a blank or zero excess price means free. Layer decomposition reserves the maximum output count at the higher tier price, then settles actual outputs and refunds the difference.",
  "layerBillingHint": "Layer billing: uses the 1.5K / 2K prices on the right, summed by each output's actual pixel area, including the base image. Excess reference charges apply once per task.",
  "layerBillingHint55": "5.5 charges each reference by default. Configure its input price. Layer decomposition reserves 30 outputs by default, or a requested 2–100 including the base, then settles by actual pixel area."
}
