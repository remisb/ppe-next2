import type { AssetKind, HeldAsset, SimProvider } from '@ppe/api-client'
import { useApi, useSession } from '@ppe/app-shell'
import { Button } from '@ppe/ui/components/button'
import { DisclosureSection } from '@ppe/ui/components/disclosure-section'
import { RuleList } from '@ppe/ui/components/rule-list'
import { Loaded } from '@ppe/ui/components/states'
import { useRememberedOpen } from '@ppe/ui/lib/remembered-open'
import { SimGive } from '@ppe/ui/lib/sim-icons'
import { type Loaded as Load, errorText } from '@ppe/ui/lib/use-load'
import { cn } from '@ppe/ui/lib/utils'
import { linkVariants } from '@ppe/ui/components/link'
import { Plus } from 'lucide-react'
import { useState } from 'react'

import { NotReturnedBadge, ReturnButton, StatusBadge } from '@/components/asset-controls'
import { type AssetSheet, AssetSheets } from '@/components/asset-sheets'
import type { PickedEmployee } from '@/components/employee-picker'
import { t } from '@/i18n'
import { categoryLabel, documentsText, formatDay, managePermission, todayIn } from '@/lib/assets'
import { useOpenKey } from '@/lib/open-sections'
import { type Route, linkTo } from '@/lib/router'

const link = linkVariants({ weight: 'medium', className: 'font-mono' })

/**
 * Give SIM, Give Asset and Return, held by the employee's record (WARE-66),
 * so the Given SIM and Equipment sections and Actions ▾ open the same sheets
 * on whichever tab is open. onDone has the message, for the record to show
 * and to read the assets held again.
 */
export function useAssetSheets(
  employee: PickedEmployee | undefined,
  timeZone: string | undefined,
  providers: readonly SimProvider[] | undefined,
  onDone: (message: string) => void,
) {
  const { client } = useApi()
  const [sheet, setSheet] = useState<AssetSheet>(null)
  // Return (S13: leaving the company means returning each asset): the sheet needs the card as its page has it.
  const [fetching, setFetching] = useState<string>()
  const startReturn = async (h: Pick<HeldAsset, 'asset'>) => {
    setFetching(h.asset.id)
    try {
      setSheet({ kind: 'return', asset: await client.assets.get(h.asset.id) })
    } catch (err) {
      onDone(errorText(err))
    } finally {
      setFetching(undefined)
    }
  }
  const element = (
    <AssetSheets
      sheet={sheet}
      today={todayIn(timeZone)}
      providers={providers}
      onChange={setSheet}
      onDone={(m) => {
        setSheet(null)
        onDone(m)
      }}
    />
  )
  return {
    giveTo: (assetKind: AssetKind) => employee && setSheet({ kind: 'giveTo', employee, assetKind }),
    startReturn: (h: Pick<HeldAsset, 'asset'>) => void startReturn(h),
    fetching,
    element,
  }
}

export type AssetSheetsState = ReturnType<typeof useAssetSheets>

/**
 * Given SIM and Equipment on an employee's page (assets brief §1, §18): the
 * assets of one kind they hold, then those they held, each linking to its
 * page; and Give SIM or Give Asset with them already chosen (§6). The assets
 * are read once for the record (held) and the sheets are the record's
 * (useAssetSheets). Workwear stays in Items given: the categories are kept
 * apart on one page, not in separate systems.
 */
export function HeldAssets({
  kind,
  employee,
  held,
  sheets,
  navigate,
}: {
  kind: AssetKind
  employee: PickedEmployee
  /** The employee's assignments, both kinds, read once for the record. */
  held: Load<HeldAsset[]>
  sheets: AssetSheetsState
  navigate: (to: Route) => void
}) {
  const canManage = useSession().can(managePermission(kind))
  const sim = kind === 'SIM'
  // Closed at first, as the page's other sections, then as the user left it. Give opens
  // it, so the new card shows, without changing what is remembered.
  const [remembered, remember] = useRememberedOpen(useOpenKey(sim ? 'employee.sim' : 'employee.equipment'), false)
  const [opened, setOpened] = useState(false)
  const open = remembered || opened
  const rows = (held.data ?? []).filter((h) => h.asset.kind === kind)
  const heading = `held-${kind.toLowerCase()}`

  return (
    <DisclosureSection
      id={heading}
      title={sim ? t.assets.givenSim : t.assets.equipmentSection}
      count={held.data ? rows.length : undefined}
      description={sim ? t.assets.givenSimIntro : t.assets.equipmentIntro}
      open={open}
      onOpenChange={(next) => {
        setOpened(false)
        remember(next)
      }}
      action={
        canManage ? (
          <Button
            size="sm"
            variant="outline"
            onClick={() => {
              setOpened(true)
              sheets.giveTo(kind)
            }}
          >
            {/* Given SIM's Give SIM draws the card with an arrow out, as a SIM card's own action bar does. */}
            {sim ? <SimGive aria-hidden /> : <Plus aria-hidden />} {sim ? t.assets.giveSimCard : t.assets.giveAsset}
          </Button>
        ) : null
      }
    >
      <Loaded load={held} empty={rows.length === 0} emptyState={sim ? t.assets.noGivenSim(employee.full_name) : t.assets.noEquipmentGiven(employee.full_name)}>
        {() => (
          <RuleList>
            {rows.map((h) => (
              <HeldRow key={h.id} held={h} navigate={navigate} onReturn={canManage ? () => sheets.startReturn(h) : undefined} busy={sheets.fetching === h.asset.id} />
            ))}
          </RuleList>
        )}
      </Loaded>
    </DisclosureSection>
  )
}

function HeldRow({ held: h, navigate, onReturn, busy }: { held: HeldAsset; navigate: (to: Route) => void; onReturn: (() => void) | undefined; busy: boolean }) {
  const open = h.returned_date === null
  return (
    <li className={cn('flex items-start gap-3 text-sm', !open && 'text-muted-foreground')}>
      <div className="min-w-0 flex-1">
        <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
          <a {...linkTo({ name: 'asset', id: h.asset.id }, navigate)} className={link}>
            {h.asset.inventory_no}
          </a>
          {h.asset.kind === 'SIM' ? (
            <>
              <span className="font-mono">{h.asset.phone_no ?? h.asset.sim_no}</span>
              <span>{h.asset.provider}</span>
            </>
          ) : (
            <>
              <span>{h.asset.name}</span>
              {h.asset.category ? <span className="text-muted-foreground">{categoryLabel(h.asset.category)}</span> : null}
            </>
          )}
          {h.asset.connection_status ? <StatusBadge status={h.asset.connection_status} /> : null}
          {h.not_returned_at && open ? <NotReturnedBadge kind={h.asset.kind} /> : null}
        </div>
        <div className="text-xs text-muted-foreground">
          {t.assets.givenOnDate(formatDay(h.given_date))} ·{' '}
          {h.returned_date ? t.assets.returnedOnDate(formatDay(h.returned_date)) : t.assets.stillHeld} · {t.assets.daysHeld(h.days_held)}
          {documentsText(h) ? ` · ${documentsText(h)}` : ''}
        </div>
      </div>
      {open && onReturn ? (
        <ReturnButton kind={h.asset.kind} size="sm" variant="outline" aria-label={t.assets.takeBackOf(h.asset.inventory_no)} disabled={busy} onClick={onReturn} />
      ) : null}
    </li>
  )
}
