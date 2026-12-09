import type { AppChannel, AppVersion, LauncherApp } from '@ppe/api-client'
import { useApi } from '@ppe/app-shell'
import { CHANNELS, channelName } from '@ppe/launcher'
import { Badge } from '@ppe/ui/components/badge'
import { DisclosureSection } from '@ppe/ui/components/disclosure-section'
import { DropdownMenuItem } from '@ppe/ui/components/dropdown-menu'
import { MoreActions } from '@ppe/ui/components/more-actions'
import { RelativeDate } from '@ppe/ui/components/relative-date'
import { ActionError, ErrorState, ListSkeleton } from '@ppe/ui/components/states'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@ppe/ui/components/table'
import { useAction } from '@ppe/ui/lib/use-action'
import { useLoad } from '@ppe/ui/lib/use-load'
import { useState } from 'react'

import { t } from '@/i18n'

/**
 * A published app's versions and channels (ADR 0006, phase 3): which version
 * each channel opens and who sees it; Make Stable, Beta or Preview on any
 * version (promoting, or rolling back to an older one). A deploy publishes to
 * Preview (and Stable, for an app with none yet), so a note says when Preview
 * is newer than Stable. A published app with no build yet says how one is
 * published. Builds are in the files store, on the apps origin (A15-3c).
 */
export function AppReleases({ app, timeZone, onChanged }: { app: LauncherApp; timeZone: string | undefined; onChanged: () => void }) {
  const { client } = useApi()
  const releases = useLoad(() => client.apps.releases(app.slug), [app.slug])
  const action = useAction()
  const [done, setDone] = useState<string>()
  const channels = releases.data?.channels ?? []
  const versions = releases.data?.versions ?? []

  const stable = channels.find((c) => c.name === 'stable')
  const preview = channels.find((c) => c.name === 'preview')
  const publishedAt = (version: string | undefined) => versions.find((v) => v.version === version)?.published_at ?? ''
  // A deploy reaches only Preview: say so while Stable is behind it.
  const behind = stable && preview && preview.version !== stable.version && publishedAt(preview.version) > publishedAt(stable.version)

  const point = (name: string, version: AppVersion) =>
    void action.run(async () => {
      await client.apps.pointChannel(app.slug, name, { version: version.version })
      releases.reload()
      onChanged()
      setDone(t.apps.channelMoved(channelName(name), version.version))
    })

  return (
    <DisclosureSection id="app-releases" title={t.apps.releases} count={versions.length || undefined} rememberAs="app-releases" className="mb-0">
      {releases.error ? (
        <ErrorState error={releases.error} onRetry={releases.reload} />
      ) : !releases.data ? (
        <ListSkeleton rows={3} />
      ) : versions.length === 0 ? (
        <p className="text-sm text-muted-foreground">{t.apps.notPublished}</p>
      ) : (
        <div className="flex flex-col gap-4">
          <section aria-label={t.apps.channels} className="flex flex-col gap-2">
            <h3 className="text-sm font-semibold">{t.apps.channels}</h3>
            {behind ? (
              <p role="status" className="rounded-lg bg-warning/10 px-3 py-2 text-sm">
                {t.apps.previewAhead(preview.version)}
              </p>
            ) : null}
            <ul className="flex flex-col gap-2">
              {channels.map((c) => (
                <li key={c.name} className="flex flex-wrap items-center gap-x-3 gap-y-1 rounded-lg border border-border p-3 text-sm">
                  <span className="min-w-0 flex-1">
                    <span className="flex flex-wrap items-center gap-2 font-medium">
                      {channelName(c.name)}
                      <code className="text-xs font-normal text-muted-foreground">{c.version}</code>
                    </span>
                    <span className="block text-xs text-muted-foreground">{whoSees(c)}</span>
                  </span>
                </li>
              ))}
            </ul>
          </section>
          <section aria-label={t.apps.versions} className="flex flex-col gap-2">
            <h3 className="text-sm font-semibold">{t.apps.versions}</h3>
            <Table stack="list" stackBelow="md">
              <TableHeader>
                <TableRow>
                  <TableHead>{t.apps.version}</TableHead>
                  <TableHead>{t.apps.publishedAt}</TableHead>
                  <TableHead>
                    <span className="sr-only">{t.apps.actionsColumn}</span>
                  </TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {versions.map((v) => {
                  const on = channels.filter((c) => c.version === v.version)
                  return (
                    <TableRow key={v.version}>
                      <TableCell className="whitespace-normal stacked:w-auto stacked:min-w-0 stacked:flex-1">
                        <code className="text-xs">{v.version}</code>
                        <span className="mt-1 flex flex-wrap gap-1">
                          {on.map((c) => (
                            <Badge key={c.name} variant={c.name === 'stable' ? 'default' : 'secondary'}>
                              {channelName(c.name)}
                            </Badge>
                          ))}
                          <span className="text-xs text-muted-foreground">
                            {t.apps.profiles[v.profile]} · {t.apps.files(v.files, v.bytes)}
                            {v.commit ? ` · ${v.commit}` : ''}
                          </span>
                        </span>
                      </TableCell>
                      <TableCell className="whitespace-nowrap text-muted-foreground">
                        <RelativeDate iso={v.published_at} timeZone={timeZone} />
                      </TableCell>
                      <TableCell className="w-0 text-right stacked:w-auto">
                        <MoreActions label={t.apps.versionActions(v.version)}>
                          {CHANNELS.map((name) => (
                            <DropdownMenuItem key={name} disabled={on.some((c) => c.name === name) || action.pending} onClick={() => point(name, v)}>
                              {t.apps.makeChannel(channelName(name))}
                            </DropdownMenuItem>
                          ))}
                        </MoreActions>
                      </TableCell>
                    </TableRow>
                  )
                })}
              </TableBody>
            </Table>
          </section>
          <ActionError error={action.error} />
          {done ? (
            <p role="status" className="text-sm text-muted-foreground">
              {done}
            </p>
          ) : null}
        </div>
      )}
    </DisclosureSection>
  )
}

/** Who sees a channel: Stable whoever sees the app, Beta and Preview testers. */
const whoSees = (c: AppChannel): string => (c.name === 'stable' ? t.apps.seenByApp : t.apps.seenByTesters)
