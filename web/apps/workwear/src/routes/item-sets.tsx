import type { CatalogueItem, ItemSet } from '@ppe/api-client'
import { ApiError } from '@ppe/api-client'
import { useApi, useSession } from '@ppe/app-shell'
import { ChangeList, auditText } from '@ppe/audit'
import { Button, buttonVariants } from '@ppe/ui/components/button'
import { Card, CardContent, CardHeader, CardTitle } from '@ppe/ui/components/card'
import { DropdownMenuItem } from '@ppe/ui/components/dropdown-menu'
import { Field, Input, Select, Textarea, controlProps } from '@ppe/ui/components/field'
import { FormSheet, FormSheetActions } from '@ppe/ui/components/form-sheet'
import { ExportSheet } from '@ppe/ui/components/export-sheet'
import { MoreActions } from '@ppe/ui/components/more-actions'
import { linkVariants } from '@ppe/ui/components/link'
import { ActionError, Loaded, PageHeader } from '@ppe/ui/components/states'
import { newestFirst } from '@ppe/ui/lib/sort'
import { combineLoads, errorText, useLoad } from '@ppe/ui/lib/use-load'
import { useAction } from '@ppe/ui/lib/use-action'
import { ArrowDown, ArrowUp, ClipboardList, Download, Plus, X } from 'lucide-react'
import { type FormEvent, useEffect, useMemo, useState } from 'react'

import { InactiveItemBadge, InactiveSetBadge, IncompleteBadge } from '@/components/status-badges'
import { t } from '@/i18n'
import { itemSetExportColumns, itemSetExportRows } from '@/lib/item-set-export'
import { type SetTotal, setTotal } from '@/lib/records'
import { type Route, linkTo } from '@/lib/router'
import { formatEuro } from '@/lib/utils'

/**
 * Item Sets: reusable lists of catalogue items with default quantities. A set
 * stores no sizes, prices or service periods; applying it resolves them fresh.
 * Each card shows what the set comes to at today's prices, and Use in new
 * order starts Create Order with its items.
 */
export function ItemSets({ navigate }: { navigate: (to: Route) => void }) {
  const { client } = useApi()
  const session = useSession()
  const canManageItems = session.can('catalogue.item_set.write')
  const canExport = session.can('workwear.data.export')
  // Newest first, as every list of records opens (WARE-55); the cards and Export alike.
  const sets = useLoad(() => client.itemSets.list().then(newestFirst))
  const catalogue = useLoad(() => client.catalogue.list())
  const [editing, setEditing] = useState<ItemSet | 'new' | null>(null)
  const [changes, setChanges] = useState<ItemSet | null>(null)
  const [exporting, setExporting] = useState(false)
  const action = useAction()

  const itemsById = useMemo(() => new Map((catalogue.data ?? []).map((i) => [i.id, i])), [catalogue.data])
  // Export: a row per item in each set, the sets in the screen's order (cards, so nothing to tick).
  const exportRows = useMemo(() => itemSetExportRows(sets.data ?? [], itemsById), [sets.data, itemsById])

  const remove = (s: ItemSet) =>
    action.run(
      async () => {
        await client.itemSets.remove(s.id)
        sets.reload()
      },
      { confirm: t.catalogue.confirmDeleteSet(s.name) },
    )

  return (
    <>
      <PageHeader
        title={t.catalogue.setsTitle}
        description={t.catalogue.setsDescription}
        secondary={canExport ? [{ label: t.common.export, icon: Download, onClick: () => setExporting(true), showFrom: 'md', disabled: exportRows.length === 0 }] : []}
        primary={canManageItems ? { label: t.catalogue.addItemSet, short: t.common.add, icon: Plus, onClick: () => setEditing('new') } : undefined}
      />
      <ActionError error={action.error} />
      {/* The header's Add Item Set is the next step after an empty list; a second button would only repeat it. */}
      <Loaded load={combineLoads(sets, catalogue)} empty={([list]) => list.length === 0} emptyState={t.catalogue.noSets}>
        {([list]) => (
          <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
            {list.map((s) => (
              <Card key={s.id}>
                <CardHeader>
                  <CardTitle className="flex flex-wrap items-center gap-2">
                    {s.name}
                    {s.active ? null : <InactiveSetBadge />}
                  </CardTitle>
                  {s.description ? <p className="text-sm text-muted-foreground">{s.description}</p> : null}
                  <p className="text-sm font-medium tabular-nums">
                    <SetTotalText total={setTotal(s, itemsById)} />
                  </p>
                </CardHeader>
                <CardContent className="flex flex-1 flex-col">
                  <ol className="mb-4 list-decimal space-y-1 pl-5 text-sm">
                    {s.lines.map((l) => {
                      const item = itemsById.get(l.catalogue_item_id)
                      return (
                        <li key={l.catalogue_item_id}>
                          {item ? (
                            <a {...linkTo({ name: 'catalogue', item: item.id }, navigate)} className={linkVariants()}>
                              {item.name}
                            </a>
                          ) : (
                            t.catalogue.deletedItem
                          )}{' '}
                          × {l.default_quantity}
                          {item ? (
                            // What stops the line from being ordered as it is: an inactive item, a missing price or service period.
                            <span className="ml-2 inline-flex gap-1 align-middle empty:hidden">
                              {item.active ? null : <InactiveItemBadge />}
                              <IncompleteBadge item={item} />
                            </span>
                          ) : null}
                        </li>
                      )
                    })}
                  </ol>
                  <div className="mt-auto flex flex-wrap gap-2">
                    {s.active ? (
                      <a
                        {...linkTo({ name: 'createOrder', prefill: { items: s.lines.map((l) => ({ id: l.catalogue_item_id, quantity: l.default_quantity })) } }, navigate)}
                        aria-label={t.catalogue.useInNewOrderFor(s.name)}
                        className={buttonVariants({ size: 'sm' })}
                      >
                        <ClipboardList aria-hidden /> {t.catalogue.useInNewOrder}
                      </a>
                    ) : null}
                    {canManageItems ? (
                      <>
                        <Button size="sm" variant="outline" onClick={() => setEditing(s)}>
                          {t.common.edit}
                        </Button>
                        <MoreActions label={t.common.moreActions(s.name)}>
                          <DropdownMenuItem onClick={() => setChanges(s)}>{auditText().changes}</DropdownMenuItem>
                          <DropdownMenuItem variant="destructive" onClick={() => void remove(s)}>
                            {t.catalogue.deleteItemSet}
                          </DropdownMenuItem>
                        </MoreActions>
                      </>
                    ) : null}
                  </div>
                </CardContent>
              </Card>
            ))}
          </div>
        )}
      </Loaded>
      <FormSheet open={changes !== null} onClose={() => setChanges(null)} title={changes?.name ?? ''} description={auditText().changesIntro}>
        {changes ? <SetChanges id={changes.id} updatedAt={changes.updated_at} /> : null}
      </FormSheet>
      {canExport ? <ExportSheet open={exporting} onClose={() => setExporting(false)} list={t.catalogue.setsTitle} columns={itemSetExportColumns()} shown={exportRows} /> : null}
      <SetForm
        set={editing}
        catalogue={catalogue.data ?? []}
        onClose={() => setEditing(null)}
        onSaved={() => {
          setEditing(null)
          sets.reload()
        }}
      />
    </>
  )
}

/** An item set's Changes (S7), read when its sheet opens. */
function SetChanges({ id, updatedAt }: { id: string; updatedAt: string }) {
  const { client } = useApi()
  const entries = useLoad(() => client.audit.history('item-sets', id), [id, updatedAt])
  const tz = useLoad(() => client.settings()).data?.timezone
  return (
    <Loaded load={entries} emptyState={auditText().noChanges}>
      {(data) => <ChangeList entries={data} timeZone={tz} />}
    </Loaded>
  )
}

/** "3 items · €274.90 today"; an item without a price is left out, and the total says so. */
function SetTotalText({ total }: { total: SetTotal }) {
  const items = t.common.items(total.items)
  return (
    <>
      {items} · {formatEuro(total.cents)}
      <span className="font-normal text-muted-foreground">{total.complete ? t.catalogue.atTodaysPrices : t.catalogue.withoutUnpriced}</span>
    </>
  )
}

interface DraftLine {
  catalogue_item_id: string
  default_quantity: string
}

function SetForm({
  set,
  catalogue,
  onClose,
  onSaved,
}: {
  set: ItemSet | 'new' | null
  catalogue: CatalogueItem[]
  onClose: () => void
  onSaved: () => void
}) {
  const { client } = useApi()
  const existing = set !== 'new' && set !== null ? set : undefined
  const [name, setName] = useState('')
  const [description, setDescription] = useState('')
  const [active, setActive] = useState(true)
  const [lines, setLines] = useState<DraftLine[]>([])
  const [adding, setAdding] = useState('')
  const [error, setError] = useState<string>()
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    setName(existing?.name ?? '')
    setDescription(existing?.description ?? '')
    setActive(existing?.active ?? true)
    setLines(existing?.lines.map((l) => ({ catalogue_item_id: l.catalogue_item_id, default_quantity: String(l.default_quantity) })) ?? [])
    setAdding('')
    setError(undefined)
  }, [set, existing])

  const nameOf = (id: string) => catalogue.find((i) => i.id === id)?.name ?? t.catalogue.deletedItem
  const available = catalogue.filter((i) => !lines.some((l) => l.catalogue_item_id === i.id))
  const qtyInvalid = lines.some((l) => !/^[1-9]\d*$/.test(l.default_quantity))

  const move = (i: number, d: -1 | 1) =>
    setLines((ls) => {
      const next = [...ls]
      const j = i + d
      if (j < 0 || j >= next.length) return ls
      ;[next[i], next[j]] = [next[j]!, next[i]!]
      return next
    })

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    if (busy || qtyInvalid) return
    const input = {
      name,
      description,
      active,
      lines: lines.map((l) => ({ catalogue_item_id: l.catalogue_item_id, default_quantity: Number(l.default_quantity) })),
    }
    setBusy(true)
    try {
      if (existing) await client.itemSets.update(existing.id, input)
      else await client.itemSets.create(input)
      onSaved()
    } catch (err) {
      setError(err instanceof ApiError && err.isConflict ? t.catalogue.setNameTaken : errorText(err))
    } finally {
      setBusy(false)
    }
  }

  return (
    <FormSheet
      open={set !== null}
      onClose={onClose}
      title={existing ? t.catalogue.editItemSet : t.catalogue.addItemSet}
footer={<FormSheetActions form="set-form" onCancel={onClose} busy={busy} disabled={!name.trim() || lines.length === 0 || qtyInvalid} />}
    >
      <form id="set-form" onSubmit={submit} className="flex flex-col gap-4">
        <Field label={t.catalogue.setName} required>{(p) => <Input {...controlProps(p)} value={name} onChange={(e) => setName(e.target.value)} />}</Field>
        <Field label={t.catalogue.setDescription}>{(p) => <Textarea {...controlProps(p)} rows={2} value={description} onChange={(e) => setDescription(e.target.value)} />}</Field>
        <label className="flex min-h-11 items-center gap-3 text-sm">
          <input type="checkbox" className="size-5 accent-primary" checked={active} onChange={(e) => setActive(e.target.checked)} /> {t.catalogue.activeInCreateOrder}
        </label>

        <div>
          <p className="mb-2 text-sm font-medium">{t.catalogue.itemsInDisplayOrder}</p>
          <ul className="flex flex-col gap-2">
            {lines.map((l, i) => (
              <li key={l.catalogue_item_id} className="flex items-center gap-1 rounded-md border border-border py-1 pr-1 pl-3 sm:gap-2">
                <span className="min-w-0 flex-1 text-sm break-words">{nameOf(l.catalogue_item_id)}</span>
                <Input
                  aria-label={t.catalogue.defaultQuantityFor(nameOf(l.catalogue_item_id))}
                  className="w-16 shrink-0 sm:w-20"
                  inputMode="numeric"
                  invalid={!/^[1-9]\d*$/.test(l.default_quantity)}
                  value={l.default_quantity}
                  onChange={(e) => setLines((ls) => ls.map((x, j) => (j === i ? { ...x, default_quantity: e.target.value } : x)))}
                />
                <Button type="button" size="icon" variant="ghost" aria-label={t.catalogue.moveUp(nameOf(l.catalogue_item_id))} disabled={i === 0} onClick={() => move(i, -1)}>
                  <ArrowUp aria-hidden />
                </Button>
                <Button type="button" size="icon" variant="ghost" aria-label={t.catalogue.moveDown(nameOf(l.catalogue_item_id))} disabled={i === lines.length - 1} onClick={() => move(i, 1)}>
                  <ArrowDown aria-hidden />
                </Button>
                <Button type="button" size="icon" variant="ghost" aria-label={t.catalogue.remove(nameOf(l.catalogue_item_id))} onClick={() => setLines((ls) => ls.filter((_, j) => j !== i))}>
                  <X aria-hidden />
                </Button>
              </li>
            ))}
          </ul>
          <div className="mt-3 flex gap-2">
            <Select aria-label={t.catalogue.itemToAdd} className="min-w-0 flex-1" value={adding} onChange={(e) => setAdding(e.target.value)}>
              <option value="">{t.catalogue.chooseItem}</option>
              {available.map((i) => (
                <option key={i.id} value={i.id}>
                  {i.name}
                  {i.active ? '' : t.catalogue.inactiveSuffix}
                </option>
              ))}
            </Select>
            <Button
              type="button"
              variant="outline"
              disabled={!adding}
              onClick={() => {
                setLines((ls) => [...ls, { catalogue_item_id: adding, default_quantity: '1' }])
                setAdding('')
              }}
            >
              {t.common.add}
            </Button>
          </div>
          {qtyInvalid ? <p className="mt-2 text-xs text-destructive">{t.catalogue.quantitiesInvalid}</p> : null}
        </div>
        {error ? <p role="alert" className="text-sm text-destructive">{error}</p> : null}
      </form>
    </FormSheet>
  )
}
