import '@xyflow/react/dist/style.css'

import type { Topology, TopologyGroup, TopologyTag } from '@ppe/api-client'
import { currentLang } from '@ppe/i18n'
import { labelIn } from '@ppe/topology'
import { Badge } from '@ppe/ui/components/badge'
import { Button } from '@ppe/ui/components/button'
import { Input } from '@ppe/ui/components/field'
import { Segmented } from '@ppe/ui/components/segmented'
import { cn } from '@ppe/ui/lib/utils'
import {
  Background,
  Controls,
  type Edge,
  Handle,
  MiniMap,
  type Node,
  type NodeProps,
  Panel,
  Position,
  ReactFlow,
  ReactFlowProvider,
  useNodesInitialized,
  useNodesState,
  useReactFlow,
} from '@xyflow/react'
import { type FormEvent, useEffect, useId, useMemo, useRef, useState } from 'react'

import { t } from '@/i18n'
import { BOX, canLink, canvasGroups, findItems, groupsOf, links, type Place, tidyLayout } from '@/lib/topology-canvas'

const lang = () => currentLang()
/** The handle a group's inner groups leave from; a tag's handle is its code. */
const INSIDE = '__inside'

interface GroupData extends Record<string, unknown> {
  group: TopologyGroup
  tags: TopologyTag[]
  selected: string | null
  found: ReadonlySet<string>
  marks: ReadonlyMap<string, readonly string[]>
  editable: boolean
  onSelect: ((item: string) => void) | undefined
}
// Not 'group': xyflow styles its own group nodes (150px wide), which would size and fit the boxes wrongly.
type GroupNode = Node<GroupData, 'topologyGroup'>

function Marks({ item, marks }: { item: string; marks: ReadonlyMap<string, readonly string[]> }) {
  return (marks.get(item) ?? []).map((m) => (
    <Badge key={m} variant={m === 'problem' ? 'destructive' : 'warning'} className="px-1.5 text-[10px]">
      {t.qualifications.marks[m as keyof typeof t.qualifications.marks] ?? m}
    </Badge>
  ))
}

/**
 * A group as the canvas draws it: its name and rule, its tags in card order.
 * In the draft each tag has a handle to draw what it opens, and the group one
 * to draw a group inside it; every group may be linked to on its left.
 */
function GroupBox({ data }: NodeProps<GroupNode>) {
  const w = t.qualifications
  const g = data.group
  const item = `group:${g.code}`
  const name = labelIn(g.labels, lang()) || g.code
  const rule = g.record ? w.record : g.choice === 'one' ? (g.min > 0 ? w.oneRequired : w.one) : g.min > 0 ? w.atLeast(g.min) : w.many
  return (
    <div
      style={{ width: BOX.width }}
      className={cn(
        'rounded-lg border-2 bg-background text-sm shadow-sm',
        data.selected === item ? 'border-primary' : g.top ? 'border-primary/40' : 'border-border',
        data.found.has(item) && 'ring-4 ring-warning/60',
        g.retired && 'opacity-60',
      )}
    >
      <Handle type="target" position={Position.Left} className={cn(!data.editable && 'opacity-0')} isConnectable={data.editable} />
      <button
        type="button"
        onClick={() => data.onSelect?.(item)}
        style={{ height: BOX.header }}
        className="flex w-full flex-col items-start justify-center gap-0.5 border-b border-border px-3 text-left"
      >
        <span className={cn('flex items-center gap-1 font-semibold', g.retired && 'line-through')}>
          {name}
          <Marks item={item} marks={data.marks} />
        </span>
        <span className="truncate text-xs text-muted-foreground">
          {rule}
          {g.top ? ` · ${w.topLevel}` : ''}
        </span>
      </button>
      {g.groups.length > 0 || data.editable ? (
        <Handle type="source" id={INSIDE} position={Position.Bottom} isConnectable={data.editable} className={cn(!data.editable && 'opacity-0')} />
      ) : null}
      {data.tags.map((x) => {
        const tag = `tag:${x.code}`
        return (
          <div key={x.code} className="relative" style={{ height: BOX.row }}>
            <button
              type="button"
              onClick={() => data.onSelect?.(tag)}
              className={cn(
                'flex h-full w-full items-center gap-1 px-3 text-left hover:bg-muted',
                data.selected === tag && 'bg-primary text-primary-foreground hover:bg-primary',
                data.found.has(tag) && 'bg-warning/30',
              )}
            >
              <span className={cn('truncate', x.retired && 'line-through opacity-70')}>{labelIn(x.labels, lang()) || x.code}</span>
              <Marks item={tag} marks={data.marks} />
            </button>
            <Handle
              type="source"
              id={x.code}
              position={Position.Right}
              isConnectable={data.editable}
              className={cn(x.opens.length === 0 && !data.editable && 'opacity-0')}
            />
          </div>
        )
      })}
      <div style={{ height: BOX.foot }} />
    </div>
  )
}

const nodeTypes = { topologyGroup: GroupBox }

export interface TopologyCanvasProps {
  topology: Topology
  /** The draft's: groups may be moved and linked, and Tidy layout saves every place. */
  editable: boolean
  selected?: string | null | undefined
  onSelect?: ((item: string) => void) | undefined
  marks?: ReadonlyMap<string, readonly string[]> | undefined
  /** Groups moved: their new places, by code. */
  onMove?: ((places: Record<string, Place>) => void) | undefined
  /** A link drawn: from a tag of a group (it opens the group), or from a group (the group goes inside it). */
  onLink?: ((from: string, tag: string | null, to: string) => void) | undefined
}

/**
 * The qualifications topology's canvas (slice Q5b, WARE-81, the mockups'
 * editor): xyflow, under the site's Content-Security-Policy (no inline styles:
 * spikes/xyflow-csp). Light or dark follows <html data-theme>, as xyflow reads it. Pan and zoom, the controls and the minimap, Find; in the
 * draft, drag a group, draw a link, Tidy layout. The outline beside it is the
 * same topology as a list.
 */
export function TopologyCanvas(props: TopologyCanvasProps) {
  return (
    <ReactFlowProvider>
      <Canvas {...props} />
    </ReactFlowProvider>
  )
}

const noMarks: ReadonlyMap<string, readonly string[]> = new Map()
/** The margin around the topology when the canvas fits it. */
const FIT = '24px'


function Canvas({ topology, editable, selected = null, onSelect, marks = noMarks, onMove, onLink }: TopologyCanvasProps) {
  const w = t.qualifications
  const flow = useReactFlow()
  const findId = useId()
  const [query, setQuery] = useState('')
  const found = useMemo(() => findItems(topology, query), [topology, query])
  const foundSet = useMemo(() => new Set(found), [found])
  // The topology by its content: an editor's re-read every 15 seconds brings an equal body anew, which must not redraw.
  const content = useMemo(() => JSON.stringify(topology), [topology])
  const shown = { selected, found: foundSet, marks, editable, onSelect }
  const build = (): GroupNode[] =>
    canvasGroups(topology).map((cg) => ({
      id: cg.group.code,
      type: 'topologyGroup',
      position: cg.place,
      draggable: editable,
      data: { group: cg.group, tags: cg.tags, ...shown },
    }))
  const [nodes, setNodes, onNodesChange] = useNodesState<GroupNode>(build())
  // Placed afresh only when the topology itself changes (a save, a Tidy layout); a drag in progress is the canvas's own.
  // biome-ignore lint/correctness/useExhaustiveDependencies: by content, not by the object
  useEffect(() => setNodes(build()), [content])
  // The selection, what is found and the marks change only the boxes' data: their places and sizes stay.
  // biome-ignore lint/correctness/useExhaustiveDependencies: shown is these
  useEffect(() => setNodes((ns) => ns.map((n) => ({ ...n, draggable: editable, data: { ...n.data, ...shown } }))), [selected, foundSet, marks, editable, onSelect])
  const edges = useMemo<Edge[]>(
    () =>
      links(topology).map((l) => ({
        id: l.id,
        source: l.from,
        sourceHandle: l.tag ?? INSIDE,
        target: l.to,
        type: l.tag ? 'default' : 'smoothstep',
        className: l.tag ? 'topology-opens' : 'topology-inside',
      })),
    // biome-ignore lint/correctness/useExhaustiveDependencies: by content, not by the object
    [content],
  )

  // Fitted to the whole topology once the boxes are measured and whenever the canvas changes size, until the
  // user moves the view (dragging the pane, zooming, Find): from then on the view is theirs.
  const moved = useRef(false)
  const section = useRef<HTMLElement>(null)
  const measured = useNodesInitialized()
  const fit = () => {
    if (!moved.current) void flow.fitView({ padding: FIT })
  }
  // biome-ignore lint/correctness/useExhaustiveDependencies: once per measuring
  useEffect(() => {
    if (measured) fit()
  }, [measured])
  // biome-ignore lint/correctness/useExhaustiveDependencies: observed once
  useEffect(() => {
    const el = section.current
    if (!el || typeof ResizeObserver === 'undefined') return
    const ro = new ResizeObserver(() => fit())
    ro.observe(el)
    return () => ro.disconnect()
  }, [])

  const find = (e: FormEvent) => {
    e.preventDefault()
    const ids = groupsOf(topology, found)
    if (ids.length === 0) return
    moved.current = true
    void flow.fitView({ nodes: ids.map((id) => ({ id })), padding: '48px', duration: 300, maxZoom: 1.2 })
  }
  const tidy = () => {
    onMove?.(tidyLayout(topology))
    moved.current = false
    requestAnimationFrame(() => fit())
  }

  return (
    <section ref={section} aria-label={w.canvasLabel} className="h-[70dvh] min-h-[28rem] overflow-hidden rounded-xl border border-border">
      <ReactFlow<GroupNode>
        nodes={nodes}
        edges={edges}
        nodeTypes={nodeTypes}
        onNodesChange={onNodesChange}
        nodesDraggable={editable}
        nodesConnectable={editable}
        elementsSelectable={false}
        edgesFocusable={false}
        minZoom={0.2}
        fitView
        fitViewOptions={{ padding: FIT }}
        // A user's move (an event, not a fit or Find) makes the view theirs.
        onMoveStart={(event) => {
          if (event) moved.current = true
        }}
        // The wheel scrolls the page past the canvas; zoom by the controls, a pinch or ctrl and the wheel.
        zoomOnScroll={false}
        preventScrolling={false}
        onNodeDragStop={(_, __, moved) => onMove?.(Object.fromEntries(moved.map((n) => [n.id, { x: Math.round(n.position.x), y: Math.round(n.position.y) }])))}
        isValidConnection={(c) => canLink(topology, c.source, c.sourceHandle && c.sourceHandle !== INSIDE ? c.sourceHandle : null, c.target)}
        onConnect={(c) => onLink?.(c.source, c.sourceHandle && c.sourceHandle !== INSIDE ? c.sourceHandle : null, c.target)}
      >
        <Background />
        <Controls showInteractive={false} />
        {/* Small, so it leaves the editor's narrower canvas room (a style set from script, which the CSP allows). */}
        <MiniMap pannable zoomable style={{ width: 140, height: 90 }} />
        <Panel position="top-left" className="flex flex-wrap items-center gap-2 rounded-lg border border-border bg-background/95 p-2">
          <form onSubmit={find} className="flex items-center gap-2">
            <label htmlFor={findId} className="sr-only">
              {w.find}
            </label>
            <Input id={findId} type="search" value={query} placeholder={w.find} className="h-9 w-52" onChange={(e) => setQuery(e.target.value)} />
            {query.trim() ? (
              <span role="status" className="text-xs text-muted-foreground">
                {w.found(found.length)}
              </span>
            ) : null}
          </form>
          {editable ? (
            <Button type="button" size="sm" variant="outline" onClick={tidy}>
              {w.tidy}
            </Button>
          ) : null}
        </Panel>
        {editable ? (
          <Panel position="bottom-center" className="max-w-md rounded-md bg-background/90 px-2 py-1 text-center text-xs text-muted-foreground">
            {w.canvasHint}
          </Panel>
        ) : null}
      </ReactFlow>
    </section>
  )
}

export type TopologyView = 'outline' | 'canvas'
const VIEW_KEY = 'ppe.qualifications.topologyView'

/** Outline or canvas, as last chosen on this device; at first the canvas from a laptop's width, the outline on a phone. */
export function useTopologyView(): [TopologyView, (v: TopologyView) => void] {
  const [view, setView] = useState<TopologyView>(() => {
    try {
      const saved = globalThis.localStorage?.getItem(VIEW_KEY)
      if (saved === 'outline' || saved === 'canvas') return saved
    } catch {
      // Storage may be refused (a private window): the width decides.
    }
    return globalThis.matchMedia?.('(min-width: 1024px)').matches ? 'canvas' : 'outline'
  })
  return [
    view,
    (v) => {
      setView(v)
      try {
        globalThis.localStorage?.setItem(VIEW_KEY, v)
      } catch {
        // Not remembered, then.
      }
    },
  ]
}

export function ViewSwitch({ view, onChange }: { view: TopologyView; onChange: (v: TopologyView) => void }) {
  const w = t.qualifications
  return (
    <Segmented
      label={w.showAs}
      layout="fit"
      value={view}
      options={[
        { value: 'outline', label: w.outlineView },
        { value: 'canvas', label: w.canvasView },
      ]}
      onChange={onChange}
    />
  )
}
