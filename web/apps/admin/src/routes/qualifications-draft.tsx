import { ApiError, type Topology, type TopologyChange, type TopologyDraft, type TopologyGroup, type TopologyLabels, type TopologyTag } from '@ppe/api-client'
import { useApi } from '@ppe/app-shell'
import { currentLang } from '@ppe/i18n'
import { labelIn } from '@ppe/topology'
import { Badge } from '@ppe/ui/components/badge'
import { DropdownMenuItem } from '@ppe/ui/components/dropdown-menu'
import { Button } from '@ppe/ui/components/button'
import { Field, Input, Select, Textarea, controlProps } from '@ppe/ui/components/field'
import { FormSheet, FormSheetActions } from '@ppe/ui/components/form-sheet'
import { Segmented } from '@ppe/ui/components/segmented'
import { ActionError, EmptyState, ErrorState, ListSkeleton, PageHeader } from '@ppe/ui/components/states'
import { StatusLine } from '@ppe/ui/components/status-line'
import { useAction } from '@ppe/ui/lib/use-action'
import { errorText } from '@ppe/ui/lib/use-load'
import { cn } from '@ppe/ui/lib/utils'
import { ArrowDown, ArrowUp, CheckCircle2, Plus, X } from 'lucide-react'
import { type FormEvent, type ReactNode, useCallback, useEffect, useId, useMemo, useRef, useState } from 'react'

import { t } from '@/i18n'
import type { Route } from '@/lib/router'
import { CODE_FORMAT, codeFrom, findItem, isNew, itemKey, looseTags, marks, moved, parseItem, sameItem } from '@/lib/topology-draft'

import { ItemName, Outline } from './qualifications'
import { TopologyCanvas, useTopologyView, ViewSwitch } from './qualifications-canvas'

const lang = () => currentLang()
const LANGS = ['en', 'lt', 'ru'] as const
/** The longest label and description the server takes (topology's maxLabel, maxDescription). */
const MAX_LABEL = 120
const MAX_DESCRIPTION = 1000
const emptyBody: Topology = { format: 'ppe.topology.v1', groups: [], tags: [], layout: {} }
/** A lock is renewed this often while held; it lapses 2 minutes after the last renewal (topology.LockTTL). */
const RENEW_MS = 30_000
/** An open editor reads the draft again this often (ADR 0011 decision 13: no push channel). */
const REREAD_MS = 15_000

/** An item's name in the draft: its label in the language in use, else its code. */
function itemName(body: Topology, item: string): string {
  const found = findItem(body, item)
  if (!found) return parseItem(item)?.code ?? item
  return labelIn(found.kind === 'group' ? found.group.labels : found.tag.labels, lang())
}

/** A text with its empty languages left out, as the server keeps it. */
function trimmed(l: TopologyLabels): TopologyLabels {
  const out: TopologyLabels = {}
  for (const k of LANGS) if (l[k]?.trim()) out[k] = l[k]?.trim()
  return out
}

/** A change's effect on people, as the Publish dialog and the change list say it. */
function effectText(c: TopologyChange): string {
  const w = t.qualifications
  switch (c.kind) {
    case 'new':
      return w.effectNew
    case 'retired':
      return c.item.startsWith('tag:') ? w.effectRetiredTag(c.holders ?? 0) : w.effectRetiredGroup
    case 'restored':
      return w.effectRestored
    case 'edited':
      return w.effectEdited
    default:
      return c.affected === undefined ? '' : w.effectAffected(c.affected)
  }
}

type Loaded = { state: 'loading' } | { state: 'none'; message?: string } | { state: 'draft'; draft: TopologyDraft } | { state: 'error'; error: unknown }

/**
 * The qualifications topology's draft (slice Q5a, WARE-80, ADR 0011 decision
 * 13), for Manage the qualifications topology: the outline, each item chosen
 * there edited in the inspector and saved on its own, Check draft, the
 * changes and their effects, Publish… and Discard draft…. The draft is read
 * again every 15 seconds; Q6 adds item locks.
 */
export function DraftEditor({ navigate }: { navigate: (to: Route) => void }) {
  const { client } = useApi()
  const w = t.qualifications
  const [loaded, setLoaded] = useState<Loaded>({ state: 'loading' })
  const [selected, setSelected] = useState<string | null>(null)
  const [publishing, setPublishing] = useState(false)
  const [adding, setAdding] = useState<NewItem | null>(null)
  // The inspector's form holds changes not saved yet: leaving it asks first, and New… and Publish… wait for it.
  const [dirty, setDirty] = useState(false)
  const [view, setView] = useTopologyView()
  // The canvas's inputs kept equal across renders (a save's pending state, a re-read), so its boxes are not redrawn.
  const draftMarks = useMemo(() => (loaded.state === 'draft' ? marks(loaded.draft) : new Map<string, string[]>()), [loaded])
  const selectRef = useRef<(item: string) => void>(() => {})
  const stableSelect = useCallback((item: string) => selectRef.current(item), [])
  const leave = (name: string) => !dirty || window.confirm(w.leaveQuestion(name))
  const action = useAction()
  const busy = useRef(false)
  const checkRef = useRef<HTMLElement>(null)
  const sideRef = useRef<HTMLDivElement>(null)
  // An item chosen in the outline: its inspector brought into view (below the outline on a phone, at the top of the column beside it).
  const select = (item: string) => {
    if (item !== selected && selected && !leave(itemName(loaded.state === 'draft' ? loaded.draft.body : emptyBody, selected))) return
    setSelected(item)
    requestAnimationFrame(() => {
      const side = sideRef.current
      if (!side) return
      side.scrollTo?.({ top: 0 })
      if (side.getBoundingClientRect().top > window.innerHeight || side.getBoundingClientRect().bottom < 0) side.scrollIntoView({ block: 'start' })
    })
  }
  selectRef.current = select

  // Read at first and again in the background: a failed re-read keeps the draft shown (and its unsaved form);
  // a draft someone else published or discarded meanwhile is said to be gone.
  const load = useCallback(
    async (background = false) => {
      try {
        const draft = await client.qualifications.draft()
        setLoaded({ state: 'draft', draft })
      } catch (err) {
        const gone = err instanceof ApiError && err.code === 'topology.no_draft'
        setLoaded((cur) => {
          if (gone) return { state: 'none', ...(background && cur.state === 'draft' ? { message: t.qualifications.goneDraft } : {}) }
          return background && cur.state === 'draft' ? cur : { state: 'error', error: err }
        })
      }
    },
    [client],
  )
  useEffect(() => {
    void load()
    const timer = setInterval(() => {
      if (!busy.current && document.visibilityState === 'visible') void load(true)
    }, REREAD_MS)
    return () => clearInterval(timer)
  }, [load])

  /** Runs a save of the draft and shows the draft it answers; false when it failed. */
  const save = async (fn: () => Promise<TopologyDraft>): Promise<boolean> => {
    busy.current = true
    let next: TopologyDraft | undefined
    const ok = await action.run(async () => {
      next = await fn()
    })
    busy.current = false
    if (next) setLoaded({ state: 'draft', draft: next })
    return ok
  }

  const start = () => void save(() => client.qualifications.startDraft())
  /** The inspector's save: lost (the draft read again) when the item is another editor's, or its lock was taken over. */
  const saveItem = async (item: Edited, lock: string | undefined): Promise<'saved' | 'lost' | 'failed'> => {
    busy.current = true
    try {
      const q = client.qualifications
      const next = await (item.kind === 'group' ? q.saveGroup(item.value, lock) : q.saveTag(item.value, lock))
      setLoaded({ state: 'draft', draft: next })
      action.clear()
      return 'saved'
    } catch (err) {
      if (err instanceof ApiError && (err.code === 'topology.lock_lost' || err.code === 'topology.locked')) {
        await load(true)
        return 'lost'
      }
      action.fail(err)
      return 'failed'
    } finally {
      busy.current = false
    }
  }

  if (loaded.state === 'loading') return <ListSkeleton />
  if (loaded.state === 'error') return <ErrorState error={loaded.error} onRetry={() => void load()} />

  const back = {
    label: w.backToVersions,
    onClick: () => {
      if (loaded.state !== 'draft' || !selected || leave(itemName(loaded.draft.body, selected))) navigate({ name: 'qualifications' })
    },
  }
  if (loaded.state === 'none') {
    return (
      <>
        <PageHeader title={w.title} back={back} />
        {loaded.message ? (
          <StatusLine role="status" icon={<CheckCircle2 aria-hidden />} tone="success" className="mb-4">
            {loaded.message}
          </StatusLine>
        ) : null}
        <EmptyState action={<Button onClick={start}>{w.editDraft}</Button>}>{w.noDraft}</EmptyState>
        <ActionError error={action.error} />
      </>
    )
  }

  const draft = loaded.draft
  const body = draft.body
  const discard = async () => {
    busy.current = true
    const ok = await action.run(() => client.qualifications.discardDraft(), { confirm: w.discardQuestion(draft.number) })
    busy.current = false
    if (ok) {
      setSelected(null)
      setLoaded({ state: 'none', message: w.discarded })
    }
  }
  const check = () => {
    void load()
    checkRef.current?.scrollIntoView({ block: 'start', behavior: 'smooth' })
    checkRef.current?.focus()
  }
  const loose = looseTags(body)
  const extra = <>
              <Button type="button" variant="outline" size="sm" className="justify-self-start" disabled={dirty} onClick={() => setAdding({ kind: 'group' })}>
                <Plus aria-hidden /> {w.newTopGroup}
              </Button>
              {loose.length > 0 ? (
              <div className="grid gap-1 text-sm">
                <p className="font-semibold">{w.looseTags}</p>
                <ul className="flex flex-wrap gap-2">
                  {loose.map((x) => (
                    <li key={x.code}>
                      <ItemName
                        item={itemKey('tag', x.code)}
                        label={labelIn(x.labels, lang())}
                        pick={{ selected, onSelect: select, marks: marks(draft) }}
                      />
                    </li>
                  ))}
                </ul>
              </div>
              ) : null}
            </>
  // A link drawn on the canvas: the tag opens the group, or the group goes inside the other; saved at once, as the server has the item.
  const link = (from: string, tag: string | null, to: string) => {
    if (dirty) {
      action.fail(new Error(w.saveFirst))
      return
    }
    // From the item as the draft has it now; refused while another editor holds it (Q6).
    void save(async () => {
      const q = client.qualifications
      const fresh = (await q.draft()).body
      if (tag) {
        const x = fresh.tags.find((y) => y.code === tag)
        return x ? q.saveTag({ ...x, opens: [...x.opens, to] }) : q.draft()
      }
      const g = fresh.groups.find((y) => y.code === from)
      return g ? q.saveGroup({ ...g, groups: [...g.groups, to] }) : q.draft()
    })
  }

  return (
    <>
      <PageHeader
        title={w.title}
        back={back}
        subtitle={
          <span className="flex flex-wrap items-center gap-2 text-sm">
            <span className="font-medium">{w.draftTitle(draft.number)}</span>
            <Badge variant="warning">{w.draftBadge}</Badge>
            <span className="text-muted-foreground">{w.draftNote(draft.base, draft.changes.length)}</span>
          </span>
        }
        secondary={[{ label: w.checkDraft, onClick: check, showFrom: 'md' }]}
        primary={{ label: w.publish, onClick: () => setPublishing(true), disabled: action.pending || dirty }}
        moreAsk={
          <DropdownMenuItem variant="destructive" onClick={() => void discard()}>
            {w.discardDraft}
          </DropdownMenuItem>
        }
      />
      <ActionError error={action.error} />
      <div className="mb-4">
        <ViewSwitch view={view} onChange={setView} />
      </div>
      <div
        className={cn(
          'grid items-start gap-6',
          view === 'canvas'
            ? 'lg:grid-cols-[minmax(0,1fr)_minmax(0,26rem)]'
            : 'lg:grid-cols-[minmax(0,24rem)_minmax(0,1fr)] 2xl:grid-cols-[minmax(0,30rem)_minmax(0,1fr)]',
        )}
      >
        {view === 'canvas' ? (
          <div className="grid gap-3">
            <TopologyCanvas
              topology={body}
              editable
              selected={selected}
              onSelect={stableSelect}
              marks={draftMarks}
              onMove={(places) => void save(() => client.qualifications.saveLayout(places))}
              onLink={link}
            />
            {extra}
          </div>
        ) : (
          <Outline topology={body} pick={{ selected, onSelect: select, marks: marks(draft) }} extra={extra} />
        )}
        {/* Beside a long outline, the inspector stays in sight while scrolling it (the stuck header is 4rem). */}
        <div ref={sideRef} className="grid gap-6 lg:sticky lg:top-20 lg:max-h-[calc(100dvh-6rem)] lg:overflow-y-auto lg:pr-1">
          {selected && findItem(body, selected) ? (
            <Inspector
              key={selected}
              draft={draft}
              item={selected}
              pending={action.pending}
              onDirty={setDirty}
              onSave={saveItem}
              onReload={() => load(true)}
              onError={action.fail}
              onDelete={async (lock) => {
                const p = parseItem(selected)
                if (!p) return
                busy.current = true
                let next: TopologyDraft | undefined
                const ok = await action.run(
                  async () => {
                    next = await (p.kind === 'group' ? client.qualifications.deleteGroup(p.code, lock) : client.qualifications.deleteTag(p.code, lock))
                  },
                  { confirm: w.deleteQuestion(itemName(body, selected)) },
                )
                busy.current = false
                if (ok && next) {
                  setLoaded({ state: 'draft', draft: next })
                  setSelected(null)
                }
              }}
              onAdd={setAdding}
            />
          ) : (
            <section className="rounded-xl border border-dashed border-border p-4 text-sm text-muted-foreground">
              {selected ? w.goneElsewhere : w.selectHint}
            </section>
          )}
          <CheckPanel draft={draft} sectionRef={checkRef} onSelect={select} />
          <ChangesPanel draft={draft} onSelect={select} />
        </div>
      </div>
      {adding ? (
        <NewItemSheet
          item={adding}
          body={body}
          onClose={() => setAdding(null)}
          onAdded={(next, item) => {
            setLoaded({ state: 'draft', draft: next })
            select(item)
            setAdding(null)
          }}
        />
      ) : null}
      <PublishSheet
        open={publishing}
        draft={draft}
        onClose={() => setPublishing(false)}
        onPublished={(n) => {
          setPublishing(false)
          setSelected(null)
          setLoaded({ state: 'none', message: w.published(n) })
        }}
        onStale={(next) => setLoaded({ state: 'draft', draft: next })}
      />
    </>
  )
}

type Edited = { kind: 'group'; value: TopologyGroup } | { kind: 'tag'; value: TopologyTag }

/** A new item asked for in the inspector: a tag into a group, or a group inside a group, opened by a tag, or at the top level. */
export type NewItem = { kind: 'tag'; into: string } | { kind: 'group'; inside?: string; openedBy?: string }

/** The selected item's form: its words, its rule and its links, saved whole; Retire, Restore and Delete… at once. */
function Inspector({
  draft,
  item,
  pending,
  onDirty,
  onSave,
  onDelete,
  onAdd,
  onReload,
  onError,
}: {
  draft: TopologyDraft
  item: string
  pending: boolean
  onDirty: (dirty: boolean) => void
  /** Saves the item, with the inspector's lock when it holds one: lost when the lock (or the item) is another editor's. */
  onSave: (item: Edited, lock: string | undefined) => Promise<'saved' | 'lost' | 'failed'>
  onDelete: (lock: string | undefined) => Promise<void>
  onAdd: (item: NewItem) => void
  /** Reads the draft again (the locks, another editor's saves). */
  onReload: () => Promise<void>
  onError: (err: unknown) => void
}) {
  const w = t.qualifications
  const body = draft.body
  const server = findItem(body, item)
  const current = (): Edited | undefined =>
    server ? (server.kind === 'group' ? { kind: 'group', value: server.group } : { kind: 'tag', value: server.tag }) : undefined
  const [base, setBase] = useState(current)
  const [form, setForm] = useState(current)
  const dirty = !!form && !!base && !sameItem(form.value, base.value)
  useEffect(() => onDirty(dirty), [dirty, onDirty])
  useEffect(() => () => onDirty(false), [onDirty])

  // The item's lock (Q6, ADR 0011 decision 13): taken on the form's first change, renewed every 30 seconds
  // while held, given up on Save, Undo or leaving. Another editor's lock makes the form read-only, with
  // Take over; a lock taken over drops the form's unsaved changes at the next renew or save.
  const { client } = useApi()
  const which = parseItem(item) ?? { kind: 'group' as const, code: '' }
  const [lock, setLock] = useState<string | null>(null)
  const lockRef = useRef<string | null>(null)
  lockRef.current = lock
  const [lost, setLost] = useState(false)
  const [resync, setResync] = useState(false)
  const [saving, setSaving] = useState(false)
  const heldBy = draft.locks.find((l) => l.item === item && !l.mine)
  const lockedByOther = !!heldBy && !lock
  const dropped = async () => {
    setLock(null)
    setLost(true)
    setResync(true)
    await onReload()
  }
  const release = () => {
    const l = lockRef.current
    if (!l) return
    setLock(null)
    void client.qualifications.unlock(which.kind, which.code, l).catch(() => {})
  }
  const acquiring = useRef(false)
  // biome-ignore lint/correctness/useExhaustiveDependencies: taken once per first change
  useEffect(() => {
    // Not while the form is being set back (a lock lost or refused): its unsaved changes are going, not new.
    if (!dirty || lock || resync || acquiring.current) return
    acquiring.current = true
    client.qualifications
      .lock(which.kind, which.code)
      .then(
        (l) => setLock(l.lock),
        async (err: unknown) => {
          if (err instanceof ApiError && err.code === 'topology.locked') {
            setResync(true)
            await onReload()
          } else onError(err)
        },
      )
      .finally(() => {
        acquiring.current = false
      })
  }, [dirty, lock, resync])
  // biome-ignore lint/correctness/useExhaustiveDependencies: one timer per lock
  useEffect(() => {
    if (!lock) return
    const timer = setInterval(() => {
      client.qualifications.lock(which.kind, which.code, lock).catch(async (err: unknown) => {
        if (err instanceof ApiError && err.code === 'topology.lock_lost') await dropped()
      })
    }, RENEW_MS)
    return () => clearInterval(timer)
  }, [lock])
  // biome-ignore lint/correctness/useExhaustiveDependencies: given up once, on leaving
  useEffect(() => () => release(), [])

  // The draft read again: an untouched form follows it; a touched one says when someone else changed it;
  // one whose lock was lost or refused is set back to the draft's.
  const now = current()
  useEffect(() => {
    if (resync && now) {
      setBase(now)
      setForm(now)
      setResync(false)
      return
    }
    if (!dirty && now && base && !sameItem(now.value, base.value)) {
      setBase(now)
      setForm(now)
    }
  })
  if (!form || !now) return null
  const changedElsewhere = dirty && base && !sameItem(now.value, base.value)
  const headingId = `inspector-${item}`

  const saveAs = async (next: Edited) => {
    setSaving(true)
    const had = lock
    const result = await onSave(next, had ?? undefined)
    setSaving(false)
    if (result === 'saved') {
      setBase(next)
      setForm(next)
      setLost(false)
      release()
    } else if (result === 'lost') {
      if (had) setLost(true)
      setLock(null)
      setResync(true)
    }
  }
  const submit = async (e: FormEvent) => {
    e.preventDefault()
    const value = { ...form.value, labels: trimmed(form.value.labels), description: trimmed(form.value.description) }
    await saveAs({ ...form, value } as Edited)
  }
  // At once, from the item as the draft has it now (not as last read).
  const retire = async () => {
    try {
      const fresh = findItem((await client.qualifications.draft()).body, item)
      if (!fresh) return
      const v = fresh.kind === 'group' ? fresh.group : fresh.tag
      await saveAs({ kind: fresh.kind, value: { ...v, retired: !v.retired } } as Edited)
    } catch (err) {
      onError(err)
    }
  }
  const takeOver = async () => {
    try {
      const l = await client.qualifications.takeOver(which.kind, which.code)
      setLock(l.lock)
      setLost(false)
      setResync(true)
      await onReload()
    } catch (err) {
      onError(err)
    }
  }
  // An edit: the form's own again, so a "taken over" notice has been read.
  const setValue = (patch: Partial<TopologyGroup> | Partial<TopologyTag>) => {
    setLost(false)
    setForm({ ...form, value: { ...form.value, ...patch } } as Edited)
  }
  const labelsOf = (k: 'labels' | 'description', l: (typeof LANGS)[number], v: string) => setValue({ [k]: { ...form.value[k], [l]: v } })
  const isGroup = form.kind === 'group'
  const kicker = form.kind === 'tag' ? w.kickerTag : form.value.record ? w.kickerRecord : w.kickerGroup
  const name = labelIn(form.value.labels, lang()) || form.value.code

  return (
    <section aria-labelledby={headingId} className="grid gap-4 rounded-xl border border-border p-4">
      <div className="grid gap-0.5">
        <span className="text-xs text-muted-foreground">{kicker}</span>
        <h2 id={headingId} className={cn('text-lg font-semibold', form.value.retired && 'line-through')}>
          {name}
        </h2>
        <span className="text-xs text-muted-foreground">
          {w.code} <code className="text-foreground">{form.value.code}</code> · {w.codeFixed}
        </span>
      </div>
      {form.value.retired ? (
        <p role="note" className="rounded-md border border-warning/40 bg-warning/10 px-3 py-2 text-sm">
          {w.retiredNote}
        </p>
      ) : null}
      {changedElsewhere ? (
        <p role="note" className="rounded-md border border-warning/40 bg-warning/10 px-3 py-2 text-sm">
          {w.changedElsewhere}
        </p>
      ) : null}
      {lost ? (
        <p role="alert" className="rounded-md border border-destructive/50 px-3 py-2 text-sm">
          {w.takenOver(heldBy?.name || w.anotherEditor)}
        </p>
      ) : null}
      {lockedByOther ? (
        <div role="status" className="grid gap-2 rounded-md bg-muted px-3 py-2 text-sm">
          <p>{w.lockedNote(heldBy?.name || w.anotherEditor)}</p>
          <Button type="button" size="sm" variant="outline" className="justify-self-start" onClick={() => void takeOver()}>
            {w.takeOver}
          </Button>
        </div>
      ) : null}
      <form onSubmit={(e) => void submit(e)} noValidate>
        <fieldset disabled={lockedByOther} className="grid min-w-0 gap-4">
        <fieldset className="grid gap-2">
          <legend className="mb-1 text-sm font-medium">{w.labels}</legend>
          {LANGS.map((l) => (
            <Field key={l} label={w.labelIn[l]} required={l === 'en'} error={l === 'en' && !form.value.labels.en?.trim() ? w.labelRequired : undefined}>
              {(p) => (
                <Input
                  {...controlProps(p)}
                  maxLength={MAX_LABEL}
                  value={form.value.labels[l] ?? ''}
                  placeholder={l === 'en' ? undefined : w.usesEnglish}
                  onChange={(e) => labelsOf('labels', l, e.target.value)}
                />
              )}
            </Field>
          ))}
        </fieldset>
        <fieldset className="grid gap-2">
          <legend className="mb-1 text-sm font-medium">{w.descriptionLabel}</legend>
          {LANGS.map((l) => (
            <Field key={l} label={w.descriptionIn(w.labelIn[l])}>
              {(p) => (
                <Textarea
                  {...controlProps(p)}
                  rows={2}
                  maxLength={MAX_DESCRIPTION}
                  value={form.value.description[l] ?? ''}
                  placeholder={l === 'en' ? undefined : w.usesEnglish}
                  onChange={(e) => labelsOf('description', l, e.target.value)}
                />
              )}
            </Field>
          ))}
        </fieldset>
        {isGroup ? <GroupRule group={form.value as TopologyGroup} onChange={setValue} /> : null}
        {isGroup && !(form.value as TopologyGroup).record ? (
          <LinkList
            title={w.tagsInOrder}
            codes={(form.value as TopologyGroup).tags}
            nameOf={(c) => itemName(body, itemKey('tag', c))}
            options={body.tags.filter((x) => !(form.value as TopologyGroup).tags.includes(x.code))}
            addLabel={w.addTag}
            newLabel={w.newTag}
            onChange={(tags) => setValue({ tags })}
            newDisabled={dirty}
            onNew={() => onAdd({ kind: 'tag', into: form.value.code })}
          />
        ) : null}
        {isGroup ? (
          <LinkList
            title={w.groupsInside}
            codes={(form.value as TopologyGroup).groups}
            nameOf={(c) => itemName(body, itemKey('group', c))}
            options={body.groups.filter((g) => !g.top && g.code !== form.value.code && !(form.value as TopologyGroup).groups.includes(g.code))}
            addLabel={w.addGroup}
            newLabel={w.newGroup}
            onChange={(groups) => setValue({ groups })}
            newDisabled={dirty}
            onNew={() => onAdd({ kind: 'group', inside: form.value.code })}
          />
        ) : (
          <LinkList
            title={w.opensGroups}
            codes={(form.value as TopologyTag).opens}
            nameOf={(c) => itemName(body, itemKey('group', c))}
            options={body.groups.filter((g) => !g.top && !(form.value as TopologyTag).opens.includes(g.code))}
            addLabel={w.addGroup}
            newLabel={w.newGroup}
            onChange={(opens) => setValue({ opens })}
            newDisabled={dirty}
            onNew={() => onAdd({ kind: 'group', openedBy: form.value.code })}
          />
        )}
        <div className="flex flex-wrap items-center gap-2 border-t border-border pt-4">
          <Button type="submit" disabled={!dirty || pending || saving || !form.value.labels.en?.trim()}>
            {w.saveItem}
          </Button>
          <Button
            type="button"
            variant="outline"
            disabled={!dirty || pending || saving}
            onClick={() => {
              setForm(now)
              release()
            }}
          >
            {w.undo}
          </Button>
          <span className="flex-1" />
          <Button type="button" variant="outline" disabled={pending || saving || dirty} onClick={() => void retire()}>
            {now.value.retired ? w.restore : isGroup ? w.retireGroup : w.retireTag}
          </Button>
          {isNew(draft, item) ? (
            <Button type="button" variant="outline" className="text-destructive" disabled={pending || saving} onClick={() => void onDelete(lock ?? undefined)}>
              {w.deleteItem}
            </Button>
          ) : null}
        </div>
        </fieldset>
      </form>
    </section>
  )
}

/** A group's rule: One or Many, and its minimum; a top-level or record group says so. */
function GroupRule({ group, onChange }: { group: TopologyGroup; onChange: (patch: Partial<TopologyGroup>) => void }) {
  const w = t.qualifications
  return (
    <div className="grid gap-3">
      {group.top ? <p className="text-sm text-muted-foreground">{w.topLevelNote}</p> : null}
      {group.record ? (
        <p className="rounded-md bg-muted px-3 py-2 text-sm">{w.recordNote}</p>
      ) : (
        <>
          <div className="grid gap-1.5">
            <span className="text-sm font-medium">{w.choice}</span>
            <Segmented
              label={w.choice}
              layout="fit"
              value={group.choice}
              options={[
                { value: 'one', label: w.one },
                { value: 'many', label: w.many },
              ]}
              onChange={(choice) => onChange({ choice, min: choice === 'one' ? Math.min(group.min, 1) : group.min })}
            />
            <span className="text-xs text-muted-foreground">{group.choice === 'one' ? w.choiceOne : w.choiceMany}</span>
          </div>
          <Field label={w.minimum} hint={w.minimumHint} className="max-w-40">
            {(p) => (
              <Input
                {...controlProps(p)}
                type="number"
                inputMode="numeric"
                min={0}
                max={group.choice === 'one' ? 1 : undefined}
                value={group.min}
                onChange={(e) => onChange({ min: Math.max(0, Math.trunc(Number(e.target.value) || 0)) })}
              />
            )}
          </Field>
        </>
      )}
    </div>
  )
}

/** A list of codes in card order: each moved up or down or taken out; another added from options, or a new one. */
function LinkList({
  title,
  codes,
  nameOf,
  options,
  addLabel,
  newLabel,
  onChange,
  onNew,
  newDisabled,
}: {
  title: string
  codes: readonly string[]
  nameOf: (code: string) => string
  options: readonly { code: string; labels: TopologyLabels }[]
  addLabel: string
  newLabel: string
  onChange: (codes: string[]) => void
  onNew: () => void
  /** New… saves its parent as the draft has it: not while the form holds unsaved changes. */
  newDisabled: boolean
}) {
  const w = t.qualifications
  const headingId = useId()
  const addId = useId()
  return (
    <div role="group" aria-labelledby={headingId} className="grid gap-2">
      <span id={headingId} className="text-sm font-medium">
        {title}
      </span>
      {codes.length === 0 ? <p className="text-sm text-muted-foreground">{w.none}</p> : null}
      <ul className="grid gap-1">
        {codes.map((c, i) => {
          const n = nameOf(c)
          return (
            <li key={c} className="flex items-center gap-1 rounded-md border border-border py-0.5 pr-1 pl-3 text-sm">
              <span className="flex-1">{n}</span>
              <Button type="button" size="icon-sm" variant="ghost" aria-label={w.moveUp(n)} disabled={i === 0} onClick={() => onChange(moved(codes, i, -1))}>
                <ArrowUp aria-hidden />
              </Button>
              <Button
                type="button"
                size="icon-sm"
                variant="ghost"
                aria-label={w.moveDown(n)}
                disabled={i === codes.length - 1}
                onClick={() => onChange(moved(codes, i, 1))}
              >
                <ArrowDown aria-hidden />
              </Button>
              <Button type="button" size="icon-sm" variant="ghost" aria-label={w.takeOut(n)} onClick={() => onChange(codes.filter((x) => x !== c))}>
                <X aria-hidden />
              </Button>
            </li>
          )
        })}
      </ul>
      <div className="flex flex-wrap items-end gap-2">
        <label htmlFor={addId} className="sr-only">
          {addLabel}
        </label>
        <Select
          id={addId}
          value=""
          className="w-auto min-w-48 flex-1"
          disabled={options.length === 0}
          onChange={(e) => e.target.value && onChange([...codes, e.target.value])}
        >
          <option value="">{`${addLabel}: ${w.chooseOne}`}</option>
          {options.map((o) => (
            <option key={o.code} value={o.code}>
              {labelIn(o.labels, lang()) || o.code}
            </option>
          ))}
        </Select>
        <Button type="button" variant="outline" size="sm" disabled={newDisabled} onClick={onNew}>
          <Plus aria-hidden /> {newLabel}
        </Button>
      </div>
    </div>
  )
}

/** Check draft's findings, each a way to its item. */
function CheckPanel({ draft, sectionRef, onSelect }: { draft: TopologyDraft; sectionRef: React.RefObject<HTMLElement | null>; onSelect: (item: string) => void }) {
  const w = t.qualifications
  const headingId = useId()
  return (
    <section ref={sectionRef} tabIndex={-1} aria-labelledby={headingId} className="grid gap-2 rounded-xl border border-border p-4 outline-none">
      <h2 id={headingId} className="text-base font-semibold">
        {w.checkTitle}
      </h2>
      {draft.problems.length === 0 ? (
        <p className="text-sm text-muted-foreground">{w.checkOk}</p>
      ) : (
        <>
          <p role="alert" className="text-sm text-destructive">
            {w.checkFound(draft.problems.length)}
          </p>
          <ul className="grid gap-1 text-sm">
            {draft.problems.map((p) => (
              <li key={`${p.code}|${p.item ?? ''}`} className="flex flex-wrap items-baseline gap-x-2">
                {p.item ? <ItemLink body={draft.body} item={p.item} onSelect={onSelect} /> : null}
                <span>{w.problems[p.code]}</span>
              </li>
            ))}
          </ul>
        </>
      )}
    </section>
  )
}

function ItemLink({ body, item, onSelect }: { body: Topology; item: string; onSelect: (item: string) => void }) {
  return (
    <button type="button" className="min-h-8 font-medium underline underline-offset-4" onClick={() => onSelect(item)}>
      {itemName(body, item)}
    </button>
  )
}

/** One change: its kind, item and fields, and its effect on people. */
function ChangeLine({ body, change, onSelect }: { body: Topology; change: TopologyChange; onSelect?: (item: string) => void }) {
  const w = t.qualifications
  const effect = effectText(change)
  return (
    <li className="grid gap-0.5 text-sm">
      <span className="flex flex-wrap items-baseline gap-x-2">
        <Badge variant={change.kind === 'new' || change.kind === 'restored' ? 'success' : 'warning'}>{w.changeKinds[change.kind]}</Badge>
        {onSelect ? <ItemLink body={body} item={change.item} onSelect={onSelect} /> : <span className="font-medium">{itemName(body, change.item)}</span>}
        {change.fields?.length ? <span className="text-muted-foreground">{change.fields.map((f) => w.fields[f]).join(', ')}</span> : null}
      </span>
      {effect ? <span className="text-muted-foreground">{effect}</span> : null}
    </li>
  )
}

function ChangesPanel({ draft, onSelect }: { draft: TopologyDraft; onSelect: (item: string) => void }) {
  const w = t.qualifications
  const headingId = useId()
  return (
    <section aria-labelledby={headingId} className="grid gap-2 rounded-xl border border-border p-4">
      <h2 id={headingId} className="text-base font-semibold">
        {w.changesTitle(draft.changes.length)}
      </h2>
      {draft.changes.length === 0 ? (
        <p className="text-sm text-muted-foreground">{w.noChanges}</p>
      ) : (
        <ul className="grid gap-2">
          {draft.changes.map((c) => (
            <ChangeLine key={`${c.kind}|${c.item}`} body={draft.body} change={c} onSelect={onSelect} />
          ))}
        </ul>
      )}
    </section>
  )
}

/** A new tag in a group, or a new group inside a group, opened by a tag or at the top level: its English label and code. */
function NewItemSheet({ item, body, onClose, onAdded }: { item: NewItem; body: Topology; onClose: () => void; onAdded: (draft: TopologyDraft, item: string) => void }) {
  const { client } = useApi()
  const w = t.qualifications
  const formId = useId()
  const [label, setLabel] = useState('')
  const [code, setCode] = useState('')
  const [typedCode, setTypedCode] = useState(false)
  const [choice, setChoice] = useState<'one' | 'many'>('many')
  const [shown, setShown] = useState(false)
  const action = useAction()
  const finalCode = typedCode ? code : codeFrom(label)
  const taken = item.kind === 'tag' ? body.tags.some((x) => x.code === finalCode) : body.groups.some((g) => g.code === finalCode)
  const codeError = !CODE_FORMAT.test(finalCode) ? w.codeInvalid : taken ? w.codeTaken : undefined
  const labelError = label.trim() ? undefined : w.labelRequired
  const title = item.kind === 'tag' ? w.newTagTitle(itemName(body, itemKey('group', item.into))) : w.newGroupTitle
  const where =
    item.kind === 'group'
      ? item.inside
        ? w.inside(itemName(body, itemKey('group', item.inside)))
        : item.openedBy
          ? w.openedByTag(itemName(body, itemKey('tag', item.openedBy)))
          : w.atTopLevel
      : undefined

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setShown(true)
    if (codeError || labelError) return
    let next: TopologyDraft | undefined
    const labels = { en: label.trim() }
    const ok = await action.run(async () => {
      const q = client.qualifications
      // The parent as the draft has it now; refused while another editor holds it (Q6).
      const fresh = (await q.draft()).body
      if (item.kind === 'tag') {
        await q.saveTag({ code: finalCode, labels, description: {}, opens: [], retired: false })
        const into = fresh.groups.find((g) => g.code === item.into)
        next = into ? await q.saveGroup({ ...into, tags: [...into.tags, finalCode] }) : await q.draft()
        return
      }
      const top = !item.inside && !item.openedBy
      next = await q.saveGroup({ code: finalCode, labels, description: {}, choice, min: 0, top, record: false, groups: [], tags: [], retired: false })
      const inside = item.inside ? fresh.groups.find((g) => g.code === item.inside) : undefined
      const opener = item.openedBy ? fresh.tags.find((x) => x.code === item.openedBy) : undefined
      if (inside) next = await q.saveGroup({ ...inside, groups: [...inside.groups, finalCode] })
      if (opener) next = await q.saveTag({ ...opener, opens: [...opener.opens, finalCode] })
    })
    if (ok && next) onAdded(next, itemKey(item.kind, finalCode))
  }

  return (
    <FormSheet
      open
      onClose={onClose}
      title={title}
      {...(where ? { description: where } : {})}
      footer={<FormSheetActions form={formId} onCancel={onClose} busy={action.pending} submitLabel={w.add} />}
    >
      <form id={formId} onSubmit={(e) => void submit(e)} className="grid gap-4" noValidate>
        <Field label={w.englishLabel} required error={shown ? labelError : undefined}>
          {(p) => <Input {...controlProps(p)} maxLength={MAX_LABEL} value={label} onChange={(e) => setLabel(e.target.value)} />}
        </Field>
        <Field label={w.code} required hint={w.codeHint} error={shown || typedCode ? codeError : undefined}>
          {(p) => (
            <Input
              {...controlProps(p)}
              value={finalCode}
              spellCheck={false}
              autoCapitalize="none"
              onChange={(e) => {
                setTypedCode(true)
                setCode(e.target.value)
              }}
            />
          )}
        </Field>
        {item.kind === 'group' ? (
          <div className="grid gap-1.5">
            <span className="text-sm font-medium">{w.choice}</span>
            <Segmented
              label={w.choice}
              layout="fit"
              value={choice}
              options={[
                { value: 'one', label: w.one },
                { value: 'many', label: w.many },
              ]}
              onChange={setChoice}
            />
          </div>
        ) : null}
        <ActionError error={action.error} />
      </form>
    </FormSheet>
  )
}

/**
 * Publish…: every change and its effect, how many cards publishing leaves
 * needing a fix, and Publish version n, refused while Check draft finds a
 * problem or nothing changed. The draft published is the one shown: one
 * changed since is read again instead.
 */
function PublishSheet({
  open,
  draft,
  onClose,
  onPublished,
  onStale,
}: {
  open: boolean
  draft: TopologyDraft
  onClose: () => void
  onPublished: (n: number) => void
  onStale: (draft: TopologyDraft) => void
}) {
  const { client } = useApi()
  const w = t.qualifications
  const formId = useId()
  const action = useAction()
  const [note, setNote] = useState<ReactNode>(null)
  useEffect(() => {
    if (open) {
      action.clear()
      setNote(null)
    }
  }, [open, action.clear])
  const blocked = draft.problems.length > 0 ? w.cannotPublish : draft.changes.length === 0 ? w.nothingToPublish : undefined

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    if (blocked) return
    let stale = false
    const ok = await action.run(
      async () => {
        try {
          await client.qualifications.publish(draft.updated_at)
        } catch (err) {
          if (err instanceof ApiError && err.code === 'topology.draft_changed') {
            stale = true
            onStale(await client.qualifications.draft())
          }
          throw err
        }
      },
      { mapError: (err) => (stale ? new Error(w.draftChanged) : err) },
    )
    if (ok) onPublished(draft.number)
    else if (stale) setNote(w.draftChanged)
  }

  return (
    <FormSheet
      open={open}
      onClose={onClose}
      title={w.publishTitle(draft.number)}
      description={w.publishDescription(draft.base)}
      wide
      footer={<FormSheetActions form={formId} onCancel={onClose} busy={action.pending} disabled={!!blocked} submitLabel={w.publishVersion(draft.number)} />}
    >
      <form id={formId} onSubmit={(e) => void submit(e)} className="grid gap-4" noValidate>
        {draft.changes.length > 0 ? (
          <ul className="grid gap-3">
            {draft.changes.map((c) => (
              <ChangeLine key={`${c.kind}|${c.item}`} body={draft.body} change={c} />
            ))}
          </ul>
        ) : null}
        {draft.cards_to_fix !== null ? <p className="text-sm">{w.cardsToFix(draft.cards_to_fix)}</p> : null}
        {/* Publishing clears the locks (Q6): whoever is still editing loses their unsaved changes. */}
        {draft.locks.some((l) => !l.mine) ? (
          <p role="note" className="rounded-md border border-warning/40 bg-warning/10 px-3 py-2 text-sm">
            {w.stillEditing(
              draft.locks
                .filter((l) => !l.mine)
                .map((l) => `${l.name || w.anotherEditor} (${itemName(draft.body, l.item)})`)
                .join(', '),
            )}
          </p>
        ) : null}
        {blocked ? (
          <p role="alert" className="text-sm text-destructive">
            {blocked}
          </p>
        ) : null}
        {note && !action.error ? <p role="status">{note}</p> : null}
        {action.error ? (
          <p role="alert" className="text-sm text-destructive">
            {errorText(action.error)}
          </p>
        ) : null}
      </form>
    </FormSheet>
  )
}
