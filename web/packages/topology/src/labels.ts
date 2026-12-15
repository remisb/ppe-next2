import type { TopologyLabels } from '@ppe/api-client'

/** The app's languages. */
export type Lang = 'en' | 'lt' | 'ru'

/** labels in lang, English when that one is missing (ADR 0011 decision 8). */
export function labelIn(labels: TopologyLabels, lang: Lang): string {
  if (lang === 'lt' && labels.lt) return labels.lt
  if (lang === 'ru' && labels.ru) return labels.ru
  return labels.en ?? ''
}
