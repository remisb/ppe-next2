import { launcherText } from './text.ts'

/**
 * Published apps' channels on the apps origin (A15-3c): the foundation's
 * addresses and rules (@remisb/foundation-core), with channel names in the
 * language in use.
 */
export { channelHref, chosenHref, mayStay, screenOf, stableHref } from '@remisb/foundation-core'

/** The channels, in order: Stable, Beta, Preview. */
export const CHANNELS = ['stable', 'beta', 'preview'] as const

/** A channel's name in the language in use: Stable, Beta, Preview, or a version's name (@<version>). */
export const channelName = (name: string): string => {
  const words = launcherText().channel
  return name in words ? words[name as keyof typeof words] : name
}
