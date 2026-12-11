import { describe, expect, it } from 'vitest'

import { applyTone, autoLevels, fitWithin, histogram, identity, noEdits, straightenScale, toneTable, turn, turnedSize, unchanged } from './photo-edit'

describe('turning and sizing', () => {
  it('turns a quarter either way, round the clock', () => {
    expect(turn(0, 1)).toBe(1)
    expect(turn(3, 1)).toBe(0)
    expect(turn(0, -1)).toBe(3)
  })

  it('swaps the sides on an odd number of quarter turns', () => {
    expect(turnedSize(400, 300, 1)).toEqual([300, 400])
    expect(turnedSize(400, 300, 2)).toEqual([400, 300])
  })

  it('fits within the edge on the longer side, never enlarging', () => {
    expect(fitWithin(4000, 3000, 2048)).toEqual([2048, 1536])
    expect(fitWithin(3000, 4000, 2048)).toEqual([1536, 2048])
    expect(fitWithin(800, 600, 2048)).toEqual([800, 600])
  })
})

describe('straightenScale', () => {
  it('is 1 when not turned, and grows with the angle either way', () => {
    expect(straightenScale(400, 300, 0)).toBe(1)
    const five = straightenScale(400, 300, 5)
    expect(five).toBeGreaterThan(1)
    expect(straightenScale(400, 300, -5)).toBeCloseTo(five)
    expect(straightenScale(400, 300, 15)).toBeGreaterThan(five)
  })

  it('enlarges just enough that the frame, turned back, fits inside the picture', () => {
    const [w, h, deg] = [400, 300, 10]
    const s = straightenScale(w, h, deg)
    const a = (deg * Math.PI) / 180
    // The frame's corners, turned back by the angle, lie within the enlarged picture.
    for (const [x, y] of [
      [w / 2, h / 2],
      [-w / 2, h / 2],
    ] as const) {
      const rx = x * Math.cos(a) + y * Math.sin(a)
      const ry = -x * Math.sin(a) + y * Math.cos(a)
      expect(Math.abs(rx)).toBeLessThanOrEqual((w * s) / 2 + 1e-9)
      expect(Math.abs(ry)).toBeLessThanOrEqual((h * s) / 2 + 1e-9)
    }
  })
})

describe('tone', () => {
  it('changes nothing with no levels and Brightness and Contrast at 0', () => {
    expect(identity(toneTable(noEdits))).toBe(true)
    expect(unchanged(noEdits)).toBe(true)
    expect(unchanged({ ...noEdits, brightness: 5 })).toBe(false)
  })

  it('stretches the levels to black and white', () => {
    const t = toneTable({ levels: { lo: 50, hi: 200 }, brightness: 0, contrast: 0 })
    expect(t[50]).toBe(0)
    expect(t[200]).toBe(255)
    expect(t[125]).toBe(128)
    expect(t[20]).toBe(0)
    expect(t[230]).toBe(255)
  })

  it('brightens and darkens, and steepens or flattens around the middle', () => {
    const brighter = toneTable({ levels: null, brightness: 50, contrast: 0 })
    expect(brighter[100]).toBe(164)
    expect(toneTable({ levels: null, brightness: -50, contrast: 0 })[100]).toBe(36)
    const steeper = toneTable({ levels: null, brightness: 0, contrast: 50 })
    expect(steeper[200]).toBe(255)
    expect(steeper[100]).toBe(73)
    const flatter = toneTable({ levels: null, brightness: 0, contrast: -50 })
    expect(flatter[0]).toBe(64)
    expect(flatter[255]).toBe(191)
  })

  it('applies to red, green and blue, never to transparency', () => {
    const px = new Uint8ClampedArray([50, 125, 200, 77])
    applyTone(px, toneTable({ levels: { lo: 50, hi: 200 }, brightness: 0, contrast: 0 }))
    expect([...px]).toEqual([0, 128, 255, 77])
  })
})

describe('autoLevels', () => {
  const pixels = (values: number[]) => new Uint8ClampedArray(values.flatMap((v) => [v, v, v, 255]))

  it('finds the darkest and lightest, leaving out the extreme half percent', () => {
    // 1000 pixels from 60 to 180, and one stray black and one stray white.
    const values = Array.from({ length: 1000 }, (_, i) => 60 + Math.round((i / 999) * 120))
    const lv = autoLevels(histogram(pixels([0, 255, ...values])))
    expect(lv?.lo).toBeGreaterThanOrEqual(60)
    expect(lv?.lo).toBeLessThan(64)
    expect(lv?.hi).toBeLessThanOrEqual(180)
    expect(lv?.hi).toBeGreaterThan(176)
  })

  it('leaves alone a photo that already spans nearly black to white, or is one colour, or has none', () => {
    expect(autoLevels(histogram(pixels(Array.from({ length: 256 }, (_, i) => i))))).toBeNull()
    expect(autoLevels(histogram(pixels(Array(100).fill(128))))).toBeNull()
    expect(autoLevels(new Uint32Array(256))).toBeNull()
  })

  it('counts no transparent pixel', () => {
    const bins = histogram(new Uint8ClampedArray([255, 255, 255, 0, 10, 10, 10, 255]))
    expect(bins[255]).toBe(0)
    expect(bins[10]).toBe(1)
  })
})
