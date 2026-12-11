/**
 * Edit Photo's rules (WARE-67) as pure functions: the turn, the straightening,
 * the tone and the crop's shapes. The canvas work that applies them is
 * `components/photo-editor.tsx`'s `renderPhoto`, the same for the preview and
 * the saved photo. A photo is edited in this order: a quarter turn, then
 * straightened, then its tone (Auto-fix, Brightness, Contrast), then cropped.
 */

/** The longest edge an edited photo keeps: plenty for a profile or an ID badge, and well under the 10 MB a photo may be. */
export const WORKING_EDGE = 2048
/** The Adjust preview's longest edge: the same rendering, smaller, so a slider answers at once. */
export const PREVIEW_EDGE = 1024
/** Straighten turns at most this far either way, in degrees. */
export const MAX_STRAIGHTEN = 15
/** Brightness and Contrast go from -this to +this. */
export const MAX_TONE = 50

export interface PhotoEdits {
  /** Quarter turns clockwise, 0 to 3. */
  quarter: 0 | 1 | 2 | 3
  /** Degrees clockwise, -15 to 15; the photo is enlarged so no corner is empty. */
  straighten: number
  /** Auto-fix's levels, as measured on the photo when it was turned on; null when off. */
  levels: Levels | null
  /** -50 to 50. */
  brightness: number
  /** -50 to 50. */
  contrast: number
}

export const noEdits: PhotoEdits = { quarter: 0, straighten: 0, levels: null, brightness: 0, contrast: 0 }

/** Whether the edits change nothing (Reset's state). */
export function unchanged(e: PhotoEdits): boolean {
  return e.quarter === 0 && e.straighten === 0 && e.levels === null && e.brightness === 0 && e.contrast === 0
}

/** The crop's shapes: free, square (Profile) and 3:4 (ID badge), as width / height. */
export const cropShapes = { free: undefined, square: 1, badge: 3 / 4 } as const
export type CropShape = keyof typeof cropShapes

/** A quarter turn more (dir 1, clockwise) or less (-1). */
export function turn(q: PhotoEdits['quarter'], dir: 1 | -1): PhotoEdits['quarter'] {
  return (((q + dir) % 4) + 4) % 4 as PhotoEdits['quarter']
}

/** A picture's size after quarter turns: its sides swap on an odd number. */
export function turnedSize(width: number, height: number, quarter: number): [number, number] {
  return quarter % 2 === 1 ? [height, width] : [width, height]
}

/** width × height made to fit within edge on its longer side, never enlarged; whole pixels. */
export function fitWithin(width: number, height: number, edge: number): [number, number] {
  const k = Math.min(1, edge / Math.max(width, height))
  return [Math.max(1, Math.round(width * k)), Math.max(1, Math.round(height * k))]
}

/**
 * How much a w × h picture turned by deg degrees must be enlarged to still
 * cover the whole w × h frame, so no corner of the frame is empty: the frame,
 * turned back, must fit inside the enlarged picture.
 */
export function straightenScale(w: number, h: number, deg: number): number {
  const a = Math.abs((deg * Math.PI) / 180)
  const cos = Math.cos(a)
  const sin = Math.sin(a)
  return Math.max((w * cos + h * sin) / w, (w * sin + h * cos) / h)
}

/** Auto-fix's levels: the darkest and lightest values kept, the rest stretched between them. */
export interface Levels {
  lo: number
  hi: number
}

/** The lightness of each pixel of RGBA data, counted in 256 bins (Rec. 601 weights). */
export function histogram(rgba: ArrayLike<number>): Uint32Array {
  const bins = new Uint32Array(256)
  for (let i = 0; i + 3 < rgba.length; i += 4) {
    const a = rgba[i + 3] ?? 0
    if (a === 0) continue
    const y = Math.round(0.299 * (rgba[i] ?? 0) + 0.587 * (rgba[i + 1] ?? 0) + 0.114 * (rgba[i + 2] ?? 0))
    bins[y] = (bins[y] ?? 0) + 1
  }
  return bins
}

/**
 * Auto-fix: the lightness below which clip of the pixels lie, and above which
 * clip lie, to be stretched to black and white. A photo that already spans
 * nearly all of them, or is one flat colour, is left alone (null).
 */
export function autoLevels(bins: Uint32Array, clip = 0.005): Levels | null {
  let total = 0
  for (const n of bins) total += n
  if (total === 0) return null
  const cut = total * clip
  let lo = 0
  for (let seen = 0; lo < 255; lo++) {
    seen += bins[lo] ?? 0
    if (seen > cut) break
  }
  let hi = 255
  for (let seen = 0; hi > 0; hi--) {
    seen += bins[hi] ?? 0
    if (seen > cut) break
  }
  if (hi - lo < 8 || (lo <= 2 && hi >= 253)) return null
  return { lo, hi }
}

/**
 * The tone as a table of 256 values, applied to each of red, green and blue:
 * the levels stretched first, then Contrast around the middle grey, then
 * Brightness added. With no levels and both at 0, every value is itself.
 */
export function toneTable({ levels, brightness, contrast }: Pick<PhotoEdits, 'levels' | 'brightness' | 'contrast'>): Uint8ClampedArray {
  const table = new Uint8ClampedArray(256)
  // Contrast -50…50 as a slope from 0.5 to 2 (doubling at 50, halving at -50).
  const slope = 2 ** (contrast / MAX_TONE)
  // Brightness -50…50 as up to a quarter of the range, either way.
  const shift = (brightness / MAX_TONE) * 64
  for (let v = 0; v < 256; v++) {
    let x = levels ? ((v - levels.lo) * 255) / Math.max(1, levels.hi - levels.lo) : v
    x = (x - 127.5) * slope + 127.5 + shift
    table[v] = Math.round(x)
  }
  return table
}

/** Whether the table changes nothing, so a rendering can skip reading its pixels. */
export function identity(table: Uint8ClampedArray): boolean {
  return table.every((v, i) => v === i)
}

/** The table applied to RGBA data in place; transparency is left as it is. */
export function applyTone(rgba: Uint8ClampedArray, table: Uint8ClampedArray): void {
  for (let i = 0; i + 3 < rgba.length; i += 4) {
    rgba[i] = table[rgba[i] ?? 0] ?? 0
    rgba[i + 1] = table[rgba[i + 1] ?? 0] ?? 0
    rgba[i + 2] = table[rgba[i + 2] ?? 0] ?? 0
  }
}
