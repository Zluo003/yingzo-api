export const SEEDREAM_55_MODEL = 'seedream-5-5'
export const SEEDREAM_MODELS = ['seedream-5-0-pro', 'seedream-5-0-flash', SEEDREAM_55_MODEL]
export const SEEDREAM_PROVIDER = 'apimart_seedream'
export const SEEDREAM_PROVIDER_MAITOKEN = 'maitoken_seedream'

export type SeedreamProvider = typeof SEEDREAM_PROVIDER | typeof SEEDREAM_PROVIDER_MAITOKEN

export const SEEDREAM_PROVIDER_CONFIG: Record<
  SeedreamProvider,
  {
    baseUrl: string
    apiKeyLabel: string
    bannerTitle: string
    modelMapping: Record<string, string>
  }
> = {
  [SEEDREAM_PROVIDER]: {
    baseUrl: 'https://api.apimart.ai',
    apiKeyLabel: 'APIMart API Key',
    bannerTitle: 'Seedream 5.0 / 5.5 · APIMart',
    modelMapping: {
      'seedream-5-0-pro': 'seedream-5-0-pro',
      'seedream-5-0-flash': 'seedream-5-0-flash',
      'seedream-5-5': 'seedream-5-5',
    },
  },
  [SEEDREAM_PROVIDER_MAITOKEN]: {
    baseUrl: 'https://api.mai-token.com',
    apiKeyLabel: 'MaiToken API Key',
    bannerTitle: 'Seedream 5.0 / 5.5 · MaiToken',
    modelMapping: {
      'seedream-5-0-pro': 'seedream-5.0-pro',
      'seedream-5-0-flash': 'seedream-5.0-flash',
      'seedream-5-5': 'seedream-5.5',
    },
  },
}

export const isSeedreamModel = (model: string): boolean => SEEDREAM_MODELS.includes(model)

export const getSeedreamProvider = (
  account: { extra?: Record<string, unknown> | null } | null | undefined
): SeedreamProvider =>
  account?.extra?.image_provider === SEEDREAM_PROVIDER_MAITOKEN
    ? SEEDREAM_PROVIDER_MAITOKEN
    : SEEDREAM_PROVIDER

export const isSeedreamAccount = (account: { extra?: Record<string, unknown> | null } | null | undefined): boolean =>
  account?.extra?.image_provider === SEEDREAM_PROVIDER ||
  account?.extra?.image_provider === SEEDREAM_PROVIDER_MAITOKEN
