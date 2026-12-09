import type { AppGroup } from '@ppe/api-client'

/**
 * App Launcher's tiles come from the API (the foundation's launcher, A15-3c;
 * GET /api/v1/launcher, already filtered for the signed-in user); the rules
 * the apps apply to them are @remisb/foundation-core's. This site's groups
 * are these.
 */

/** The groups, in the launcher's order (the API's launcherConfig's Groups). */
export const APP_GROUPS: readonly AppGroup[] = ['workwear', 'assets', 'people', 'admin']

export { hasSeveralApps, inTesting } from '@remisb/foundation-core'
