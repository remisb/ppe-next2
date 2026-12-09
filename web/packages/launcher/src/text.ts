import type { AppGroup, AppStage } from '@ppe/api-client'
import { currentLang, localized } from '@ppe/i18n'
import { type LauncherWords, allLauncherWords, tileName } from '@remisb/foundation-core'

/**
 * App Launcher's words, in each language: @remisb/foundation-core's, with
 * this site's group names (the API's launcherConfig's Groups). Tiles' names
 * come with them from the API.
 */
const groups = {
  en: { workwear: 'Workwear & PPE', assets: 'Company Assets', people: 'People & Crew', admin: 'Administration' },
  lt: { workwear: 'Darbo drabužiai ir AAP', assets: 'Įmonės turtas', people: 'Žmonės ir brigados', admin: 'Administravimas' },
  ru: { workwear: 'Спецодежда и СИЗ', assets: 'Имущество компании', people: 'Люди и бригады', admin: 'Администрирование' },
} satisfies Record<'en' | 'lt' | 'ru', Record<AppGroup, string>>

type Messages = LauncherWords & { groups: Record<AppGroup, string>; stages: Record<AppStage, string> }

const words = (lang: 'en' | 'lt' | 'ru'): Messages => {
  const w = allLauncherWords[lang] as LauncherWords
  return { ...w, groups: groups[lang], stages: w.stage }
}

export const dictionaries: Record<'en' | 'lt' | 'ru', Messages> = { en: words('en'), lt: words('lt'), ru: words('ru') }

/** The launcher's words in the language in use. Never read at module level. */
export const launcherText = localized(dictionaries)

/** A tile's name in the language in use. */
export const appName = (app: { names: Record<string, string>; slug: string }): string => tileName(app, currentLang())

/** The apps' names by slug, in the language in use: what the Audit log, System and Usage call a source. */
export const appNames = (apps: readonly { names: Record<string, string>; slug: string }[]): Record<string, string> =>
  Object.fromEntries(apps.map((a) => [a.slug, appName(a)]))

/**
 * The words App Launcher's screen gets: its badges (a tile's stage and
 * chosen channel) lead with a space, so a tile's name is read apart from
 * them ("Scan SIMs Pilot", not "Scan SIMsPilot"): the foundation's screen
 * puts them inside the tile's link with nothing between.
 */
export const launcherScreenWords = (): Partial<LauncherWords> => {
  const w = launcherText()
  const apart = <K extends string>(m: Record<K, string>) => Object.fromEntries(Object.entries(m).map(([k, v]) => [k, ` ${v}`])) as Record<K, string>
  return { ...w, stage: apart(w.stage), channel: apart(w.channel) }
}

