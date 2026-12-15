import { labelIn } from './labels.ts'

describe('labelIn', () => {
  test('a missing Lithuanian or Russian label shows the English one', () => {
    const l = { en: 'Level', lt: 'Lygis' }
    expect(labelIn(l, 'en')).toBe('Level')
    expect(labelIn(l, 'lt')).toBe('Lygis')
    expect(labelIn(l, 'ru')).toBe('Level')
    expect(labelIn({ en: 'Level', ru: '' }, 'ru')).toBe('Level')
  })
})
