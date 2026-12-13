import type { CatalogueItem } from '@ppe/api-client'
import { describe, expect, it } from 'vitest'

import { guessIcon, matchItems } from './items'

const item = (name: string, details: string, supplier_code: string | null = null) => ({ id: name, name, details, supplier_code }) as CatalogueItem
const items = [item('Safety shoes', 'S3 SRC, steel toe cap', 'AVL'), item('Work jacket', 'Polyester/cotton', 'DR-1'), item('Safety helmet', 'EN 397')]

describe('Add Item search', () => {
  it('lists everything, in catalogue order, for an empty search', () => {
    expect(matchItems(items, '  ').map((i) => i.name)).toEqual(['Safety shoes', 'Work jacket', 'Safety helmet'])
  })
  it('matches every word in the name or manufacturer/model, ignoring case', () => {
    expect(matchItems(items, 'safety').map((i) => i.name)).toEqual(['Safety shoes', 'Safety helmet'])
    expect(matchItems(items, 'SAFETY 397').map((i) => i.name)).toEqual(['Safety helmet'])
    expect(matchItems(items, 'steel').map((i) => i.name)).toEqual(['Safety shoes'])
    expect(matchItems(items, 'gloves')).toEqual([])
  })
  it("matches the supplier's code, the tag beside the name (WARE-68)", () => {
    expect(matchItems(items, 'dr-1').map((i) => i.name)).toEqual(['Work jacket'])
    expect(matchItems(items, 'safety avl').map((i) => i.name)).toEqual(['Safety shoes'])
  })
})

describe('a new item\'s pictogram', () => {
  it('is suggested by its name', () => {
    expect(guessIcon('Safety shoes')).toBe('shoes')
    expect(guessIcon('Rain JACKET')).toBe('jacket')
    expect(guessIcon('Hi-vis vest')).toBe('vest')
    expect(guessIcon('Ear defenders')).toBe('ear')
    expect(guessIcon('FFP3 respirator')).toBe('mask')
    expect(guessIcon('First aid kit')).toBe('other')
  })
  it('tells a welding helmet and an insulated jacket from the plain ones', () => {
    expect(guessIcon('Welding Helmet')).toBe('welding_helmet')
    expect(guessIcon('Auto-darkening welding mask')).toBe('welding_helmet')
    expect(guessIcon('Safety helmet')).toBe('helmet')
    expect(guessIcon('Welding gloves')).toBe('gloves')
    expect(guessIcon('Insulated Jacket')).toBe('insulated_jacket')
    expect(guessIcon('Winter jacket')).toBe('insulated_jacket')
    expect(guessIcon('Thermal parka')).toBe('insulated_jacket')
    expect(guessIcon('Work jacket')).toBe('jacket')
    expect(guessIcon('Insulated gloves')).toBe('gloves')
  })
})
