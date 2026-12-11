import type { Employee } from '@ppe/api-client'
import { useApi } from '@ppe/app-shell'
import { Tooltip, TooltipContent, TooltipTrigger } from '@ppe/ui/components/tooltip'
import { cn } from '@ppe/ui/lib/utils'
import { ImagePlus } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'

import { t } from '@/i18n'
import { initials } from '@/lib/records'

// A picture is fetched once per photo and kept for the page's life: lists show
// the same avatars again as the user moves between screens.
const pictures = new Map<string, Promise<string>>()

/** The photo as an object URL; null while it loads or when it cannot be had. */
export function usePhotoUrl(employeeId: string, photoId: string | null): string | null {
  const { client } = useApi()
  const [url, setUrl] = useState<string | null>(null)
  useEffect(() => {
    setUrl(null)
    if (!photoId) return
    const key = `${employeeId}/${photoId}`
    let hit = pictures.get(key)
    if (!hit) {
      hit = client.employeePhotos.file(employeeId, photoId).then((f) => URL.createObjectURL(f.blob))
      pictures.set(key, hit)
      hit.catch(() => pictures.delete(key))
    }
    let current = true
    hit.then((u) => current && setUrl(u)).catch(() => undefined)
    return () => {
      current = false
    }
  }, [client, employeeId, photoId])
  return url
}

/** A photo, whole and uncropped within its box (letterboxed on the muted background), or the box while it loads. */
export function PhotoImage({ employeeId, photoId, alt, className }: { employeeId: string; photoId: string; alt: string; className?: string }) {
  const url = usePhotoUrl(employeeId, photoId)
  return url ? <img src={url} alt={alt} className={cn('bg-muted object-contain', className)} /> : <span aria-hidden className={cn('bg-muted', className)} />
}

/**
 * The employee's avatar: their default photo, else their initials. Decorative:
 * the name is always beside it.
 */
export function EmployeeAvatar({ employee, className }: { employee: Pick<Employee, 'id' | 'first_name' | 'last_name' | 'default_photo_id'>; className?: string }) {
  const url = usePhotoUrl(employee.id, employee.default_photo_id)
  const size = cn('flex size-9 shrink-0 items-center justify-center overflow-hidden rounded-full bg-muted text-xs font-semibold text-muted-foreground', className)
  return url ? (
    <span aria-hidden className={size}>
      <img src={url} alt="" className="size-full object-cover" />
    </span>
  ) : (
    <span aria-hidden className={size}>
      {initials(employee)}
    </span>
  )
}

/**
 * The employee's photo at the top of their record (WARE-65): the default
 * photo, else the initials, round; smaller once the record row sticks to the
 * top. onOpen makes it a button: Edit Photo for whoever manages profiles,
 * else on the page to Person, where Photos are.
 * Without a photo, onAdd (Manage employee profiles) puts Add Photo in its
 * place, choosing files; a drop anywhere on the employee adds them too.
 */
export function HeaderPhoto({
  employee,
  shown,
  size = 'page',
  onOpen,
  openLabel,
  onAdd,
  adding = false,
}: {
  employee: Pick<Employee, 'id' | 'first_name' | 'last_name' | 'full_name' | 'default_photo_id'>
  /** See employee profiles: without it, the initials only. */
  shown: boolean
  size?: 'page' | 'pane'
  onOpen?: (() => void) | undefined
  /** What onOpen does ("Edit Photo"); else the photos it opens. */
  openLabel?: string | undefined
  onAdd?: ((files: File[]) => void) | undefined
  adding?: boolean
}) {
  const input = useRef<HTMLInputElement>(null)
  const box = size === 'page' ? 'size-14 text-base in-data-stuck:size-9 in-data-stuck:text-xs' : 'size-10 text-sm in-data-stuck:size-8 in-data-stuck:text-xs'
  const ring = 'mr-2 rounded-full outline-none transition-[width,height] focus-visible:ring-3 focus-visible:ring-ring/50 motion-reduce:transition-none print:hidden'
  const who = shown ? employee : { ...employee, default_photo_id: null }
  if (shown && onAdd && !employee.default_photo_id) {
    const tx = t.employees.photos
    return (
      <>
        <input
          ref={input}
          type="file"
          accept=".jpg,.jpeg,.png,image/jpeg,image/png"
          className="hidden"
          multiple
          tabIndex={-1}
          aria-hidden
          onChange={(e) => {
            const files = [...(e.target.files ?? [])]
            e.target.value = ''
            if (files.length > 0) onAdd(files)
          }}
        />
        <Tooltip>
          <TooltipTrigger
            render={
              <button
                type="button"
                aria-label={tx.add}
                disabled={adding}
                onClick={() => input.current?.click()}
                className={cn(
                  ring,
                  box,
                  'flex shrink-0 cursor-pointer items-center justify-center border-2 border-dashed border-border text-muted-foreground hover:border-ring hover:text-foreground disabled:opacity-60',
                )}
              >
                <ImagePlus aria-hidden className="size-1/2" />
              </button>
            }
          />
          <TooltipContent aria-hidden>{`${tx.add} · ${tx.dropHint}`}</TooltipContent>
        </Tooltip>
      </>
    )
  }
  const avatar = <EmployeeAvatar employee={who} className={cn(box, !onOpen && 'mr-2')} />
  if (!onOpen || !shown) return avatar
  return (
    <button type="button" aria-label={`${openLabel ?? t.employees.photos.title}: ${employee.full_name}`} onClick={onOpen} className={cn(ring, 'shrink-0 cursor-pointer hover:opacity-90')}>
      {avatar}
    </button>
  )
}
