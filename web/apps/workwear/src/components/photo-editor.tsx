import type { Employee, EmployeePhoto } from '@ppe/api-client'
import { useApi } from '@ppe/app-shell'
import { Button } from '@ppe/ui/components/button'
import { FormSheet } from '@ppe/ui/components/form-sheet'
import { type ImageCrop, ImageCropper, cropImage } from '@ppe/ui/components/image-cropper'
import { Segmented } from '@ppe/ui/components/segmented'
import { ActionError } from '@ppe/ui/components/states'
import { useAction } from '@ppe/ui/lib/use-action'
import { cn } from '@ppe/ui/lib/utils'
import { RotateCcw, RotateCw, Undo2, WandSparkles } from 'lucide-react'
import { type FormEvent, type ReactNode, useEffect, useId, useRef, useState } from 'react'

import { t } from '@/i18n'
import {
  type CropShape,
  MAX_STRAIGHTEN,
  MAX_TONE,
  PREVIEW_EDGE,
  type PhotoEdits,
  WORKING_EDGE,
  applyTone,
  autoLevels,
  cropShapes,
  fitWithin,
  histogram,
  identity,
  noEdits,
  straightenScale,
  toneTable,
  turn,
  turnedSize,
  unchanged,
} from '@/lib/photo-edit'
import { photoProblem, photoRefusal } from '@/lib/photo-drop'

/** What Edit Photo opens: one of the employee's photos (saved as an edit of it), or a picture not saved yet. */
export type EditTarget = { kind: 'photo'; photo: EmployeePhoto } | { kind: 'file'; file: File }

/**
 * The photo turned, straightened and toned as edits say, at most edge pixels
 * on its longer side: the same for the Adjust preview and the saved photo
 * (lib/photo-edit.ts has the rules). The crop is taken from it afterwards.
 */
export function renderPhoto(picture: ImageBitmap, edits: PhotoEdits, edge: number): HTMLCanvasElement {
  const [tw, th] = turnedSize(picture.width, picture.height, edits.quarter)
  const [w, h] = fitWithin(tw, th, edge)
  const canvas = document.createElement('canvas')
  canvas.width = w
  canvas.height = h
  const ctx = canvas.getContext('2d', { willReadFrequently: true })
  if (!ctx) return canvas
  ctx.imageSmoothingQuality = 'high'
  ctx.translate(w / 2, h / 2)
  ctx.rotate(((edits.quarter * 90 + edits.straighten) * Math.PI) / 180)
  const k = w / tw
  const s = straightenScale(w, h, edits.straighten)
  ctx.scale(k * s, k * s)
  ctx.drawImage(picture, -picture.width / 2, -picture.height / 2)
  const table = toneTable(edits)
  if (!identity(table)) {
    const px = ctx.getImageData(0, 0, w, h)
    applyTone(px.data, table)
    ctx.putImageData(px, 0, 0)
  }
  return canvas
}

/** Auto-fix's levels, measured once on the whole photo (small), so the preview and the saved photo agree. */
function measureLevels(picture: ImageBitmap): PhotoEdits['levels'] {
  const [w, h] = fitWithin(picture.width, picture.height, 512)
  const canvas = document.createElement('canvas')
  canvas.width = w
  canvas.height = h
  const ctx = canvas.getContext('2d', { willReadFrequently: true })
  if (!ctx) return { lo: 0, hi: 255 }
  ctx.drawImage(picture, 0, 0, w, h)
  // Already spanning black to white: pressed, changing nothing.
  return autoLevels(histogram(ctx.getImageData(0, 0, w, h).data)) ?? { lo: 0, hi: 255 }
}

const toBlob = (canvas: HTMLCanvasElement, type: string) =>
  new Promise<Blob>((resolve, reject) => canvas.toBlob((b) => (b ? resolve(b) : reject(new Error('canvas'))), type, 0.92))

const typeOf = (target: EditTarget) => {
  const type = target.kind === 'photo' ? target.photo.content_type : target.file.type
  return type === 'image/png' ? 'image/png' : 'image/jpeg'
}

/**
 * Edit Photo (WARE-67): a photo turned, straightened, its light fixed (Auto-fix,
 * Brightness, Contrast) and cropped, free, square or 3:4 for an ID badge, all in
 * the browser; nothing is sent until Save. An employee's photo is saved as an
 * edit of it, which keeps the original; a picture just dropped or chosen is
 * saved as edited, or with Save as it is untouched. Two steps, Adjust and
 * Crop: the crop is taken from the adjusted photo, kept while its size stays.
 */
export function PhotoEditor({
  employee,
  target,
  onClose,
  onSaved,
}: {
  employee: Pick<Employee, 'id' | 'full_name'>
  target: EditTarget | null
  onClose: () => void
  /** Saved: the message to show. */
  onSaved: (message: string) => void
}) {
  // Mounted only while open, so each photo starts from its own state.
  return target ? <Editor key={target.kind === 'photo' ? target.photo.id : target.file.name} employee={employee} target={target} onClose={onClose} onSaved={onSaved} /> : null
}

function Editor({
  employee,
  target,
  onClose,
  onSaved,
}: {
  employee: Pick<Employee, 'id' | 'full_name'>
  target: EditTarget
  onClose: () => void
  onSaved: (message: string) => void
}) {
  const { client } = useApi()
  const tx = t.employees.photos
  const formId = useId()
  const action = useAction()
  const [picture, setPicture] = useState<ImageBitmap | null>(null)
  const [cannotOpen, setCannotOpen] = useState(false)
  const [mode, setMode] = useState<'adjust' | 'crop'>('adjust')
  const [edits, setEdits] = useState<PhotoEdits>(noEdits)
  const [shape, setShape] = useState<CropShape>('free')
  // The crop, and the size of the adjusted photo it was taken on: a turn changes the size and drops it.
  const [crop, setCrop] = useState<{ size: string; crop: Required<ImageCrop> } | null>(null)
  const [working, setWorking] = useState<{ canvas: HTMLCanvasElement; url: string } | null>(null)
  const preview = useRef<HTMLCanvasElement>(null)

  // The picture, upright as its camera meant it.
  useEffect(() => {
    let live = true
    let opened: ImageBitmap | null = null
    void (async () => {
      try {
        const blob = target.kind === 'photo' ? (await client.employeePhotos.file(employee.id, target.photo.id)).blob : target.file
        opened = await createImageBitmap(blob, { imageOrientation: 'from-image' })
        if (live) setPicture(opened)
        else opened.close()
      } catch {
        if (live) setCannotOpen(true)
      }
    })()
    return () => {
      live = false
      opened?.close()
    }
  }, [client, employee.id, target])

  // Adjust: the preview, drawn smaller than the saved photo by the same rendering.
  useEffect(() => {
    if (!picture || mode !== 'adjust' || !preview.current) return
    const frame = requestAnimationFrame(() => {
      const out = renderPhoto(picture, edits, PREVIEW_EDGE)
      const canvas = preview.current
      if (!canvas) return
      canvas.width = out.width
      canvas.height = out.height
      canvas.getContext('2d')?.drawImage(out, 0, 0)
    })
    return () => cancelAnimationFrame(frame)
  }, [picture, edits, mode])

  // Crop: the adjusted photo at its saved size, for the cropper to show.
  useEffect(() => {
    if (!picture || mode !== 'crop') return
    let live = true
    let url = ''
    const canvas = renderPhoto(picture, edits, WORKING_EDGE)
    void toBlob(canvas, 'image/jpeg').then((b) => {
      if (!live) return
      url = URL.createObjectURL(b)
      setWorking({ canvas, url })
    })
    return () => {
      live = false
      if (url) URL.revokeObjectURL(url)
    }
  }, [picture, edits, mode])

  const size = working ? `${working.canvas.width}x${working.canvas.height}` : ''
  const shownCrop = crop && crop.size === size ? crop.crop : undefined
  const changed = !unchanged(edits) || shownCrop !== undefined

  // The photo to save: adjusted at its saved size, then cropped when a crop was taken.
  const edited = async (): Promise<File> => {
    if (!picture) throw new Error(tx.cannotOpen)
    const type = typeOf(target)
    const canvas = working?.canvas ?? renderPhoto(picture, edits, WORKING_EDGE)
    const name = target.kind === 'photo' ? target.photo.file_name : target.file.name
    if (crop && crop.size === `${canvas.width}x${canvas.height}`) return cropImage(canvas, crop.crop, { type, quality: 0.92, name })
    return new File([await toBlob(canvas, type)], name, { type })
  }

  const save = (ev?: FormEvent) => {
    ev?.preventDefault()
    void action.run(
      async () => {
        const file = await edited()
        const why = photoProblem(file)
        if (why) throw new Error(why)
        if (target.kind === 'photo') await client.employeePhotos.edit(employee.id, target.photo.id, file)
        else await client.employeePhotos.upload(employee.id, file)
        onSaved(target.kind === 'photo' ? tx.edited(employee.full_name) : tx.added(employee.full_name))
      },
      { mapError: photoRefusal },
    )
  }
  const saveAsIs = () =>
    target.kind === 'file' &&
    void action.run(
      async () => {
        const why = photoProblem(target.file)
        if (why) throw new Error(why)
        await client.employeePhotos.upload(employee.id, target.file)
        onSaved(tx.added(employee.full_name))
      },
      { mapError: photoRefusal },
    )

  const set = (next: Partial<PhotoEdits>) => setEdits((e) => ({ ...e, ...next }))

  // Pinned to the bottom on a phone, so Save is in reach under a tall photo.
  const footer = (
    <>
      <Button type="button" variant="outline" onClick={onClose}>
        {t.common.cancel}
      </Button>
      {target.kind === 'file' ? (
        <Button type="button" variant="outline" disabled={action.pending} onClick={saveAsIs}>
          {tx.saveAsIs}
        </Button>
      ) : null}
      <Button type="submit" form={formId} disabled={action.pending || !picture || (target.kind === 'photo' && !changed)}>
        {action.pending ? tx.saving : tx.save}
      </Button>
    </>
  )

  return (
    <FormSheet
      open
      onClose={onClose}
      wide
      title={target.kind === 'file' ? tx.newTitle(employee.full_name) : tx.editTitle(employee.full_name)}
      info={target.kind === 'file' ? tx.newHint : tx.editHint}
      footer={footer}
    >
      {cannotOpen ? <p className="text-sm text-destructive">{tx.cannotOpen}</p> : null}
    <form id={formId} onSubmit={save} hidden={cannotOpen} className="flex min-h-0 flex-col gap-4">
      <Segmented
        label={tx.edit}
        layout="fit"
        value={mode}
        onChange={setMode}
        options={[
          { value: 'adjust', label: tx.adjust },
          { value: 'crop', label: tx.crop },
        ]}
      />

      {mode === 'adjust' ? (
        <>
          <div className="flex min-h-48 items-center justify-center rounded-lg bg-black">
            <canvas ref={preview} role="img" aria-label={tx.preview(employee.full_name)} className={cn('max-h-[45dvh] max-w-full', !picture && 'invisible')} />
          </div>
          <div className="flex flex-wrap gap-2">
            <Button type="button" variant="outline" size="sm" disabled={!picture} onClick={() => set({ quarter: turn(edits.quarter, -1) })}>
              <RotateCcw aria-hidden /> {tx.rotateLeft}
            </Button>
            <Button type="button" variant="outline" size="sm" disabled={!picture} onClick={() => set({ quarter: turn(edits.quarter, 1) })}>
              <RotateCw aria-hidden /> {tx.rotateRight}
            </Button>
            <Button
              type="button"
              variant="outline"
              size="sm"
              disabled={!picture}
              aria-pressed={edits.levels !== null}
              className="aria-pressed:border-primary aria-pressed:bg-primary/10"
              onClick={() => picture && set({ levels: edits.levels ? null : measureLevels(picture) })}
            >
              <WandSparkles aria-hidden /> {tx.autoFix}
            </Button>
            <Button
              type="button"
              variant="ghost"
              size="sm"
              disabled={!changed}
              onClick={() => {
                setEdits(noEdits)
                setCrop(null)
                setShape('free')
              }}
            >
              <Undo2 aria-hidden /> {tx.reset}
            </Button>
          </div>
          <div className="grid gap-3 sm:grid-cols-3">
            <Slider label={tx.straighten} value={edits.straighten} min={-MAX_STRAIGHTEN} max={MAX_STRAIGHTEN} step={0.5} unit="°" onChange={(straighten) => set({ straighten })} />
            <Slider label={tx.brightness} value={edits.brightness} min={-MAX_TONE} max={MAX_TONE} step={1} onChange={(brightness) => set({ brightness })} />
            <Slider label={tx.contrast} value={edits.contrast} min={-MAX_TONE} max={MAX_TONE} step={1} onChange={(contrast) => set({ contrast })} />
          </div>
        </>
      ) : (
        <>
          <Segmented
            label={tx.crop}
            layout="fit"
            value={shape}
            onChange={(s) => {
              setShape(s)
              setCrop(null)
            }}
            options={(Object.keys(cropShapes) as CropShape[]).map((s) => ({ value: s, label: tx.shapes[s] }))}
          />
          {working ? (
            <ImageCropper
              key={`${working.url}-${shape}`}
              label={tx.cropLabel}
              viewportClassName="max-h-[45dvh]"
              src={working.url}
              alt={tx.preview(employee.full_name)}
              {...(cropShapes[shape] !== undefined ? { aspectRatio: cropShapes[shape] } : {})}
              {...(shownCrop ? { defaultCrop: shownCrop } : {})}
              // Every change, the cropper's first box included: what is shown is what is saved.
              onCropChange={(c) => setCrop({ size, crop: c })}
            />
          ) : (
            <div className="min-h-48 rounded-lg bg-black" />
          )}
        </>
      )}

      <ActionError error={action.error} />
    </form>
    </FormSheet>
  )
}

/** A labelled range, its value beside its name; the arrow keys step it. */
function Slider({
  label,
  value,
  min,
  max,
  step,
  unit = '',
  onChange,
}: {
  label: string
  value: number
  min: number
  max: number
  step: number
  unit?: string
  onChange: (v: number) => void
}): ReactNode {
  const id = useId()
  return (
    <div className="grid gap-1 text-sm">
      <div className="flex items-baseline justify-between gap-2">
        <label htmlFor={id}>{label}</label>
        <output htmlFor={id} className="text-muted-foreground tabular-nums">
          {value > 0 ? '+' : ''}
          {value}
          {unit}
        </output>
      </div>
      <input
        id={id}
        type="range"
        min={min}
        max={max}
        step={step}
        value={value}
        onChange={(e) => onChange(Number(e.target.value))}
        className="h-11 w-full cursor-pointer accent-primary md:h-6"
      />
    </div>
  )
}
