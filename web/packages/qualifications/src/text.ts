import type { TopologyFinding } from '@ppe/api-client'
import { localized } from '@ppe/i18n'

/** The card's words (ADR 0011): the editor's, shared by the staff app and Administration's preview. */
const en = {
  // A position's role: the first position is Main, the others Additional.
  main: 'Main',
  additional: 'Additional',
  retired: 'Retired',
  // The picker: one box to type tags in, the cards it fills.
  hint: 'Type a tag, or a list’s name to switch lists. The first position is Main.',
  // The People list's filter (WARE-90): the same picker, each card a condition.
  filterHint: 'Type a tag, or a list’s name to switch lists. Each card is one condition.',
  undo: 'Undo last edit',
  startOver: 'Start over',
  noCards: 'Nothing chosen yet. Type a position to start.',
  lists: 'Lists',
  allTags: 'All tags',
  tagsFor: (part: string) => `Tags for ${part}`,
  addTagTo: (part: string) => `Add a tag to ${part}`,
  addTagPlaceholder: 'Type to add a tag…',
  moveUp: (position: string) => `Move ${position} up`,
  moveDown: (position: string) => `Move ${position} down`,
  remove: (part: string) => `Remove ${part}`,
  removeChip: (tag: string, from: string) => `Remove ${tag} from ${from}`,
  openList: 'open its list',
  replaces: (tag: string) => `replaces ${tag}`,
  required: 'required',
  stillRequired: (groups: string) => `Required · ${groups}`,
  noMatch: (typed: string) => `No tag matches “${typed}”.`,
  allChosen: 'Every tag here is chosen.',
  tagsFound: (n: number) => (n === 1 ? '1 tag' : `${n} tags`),
  keys: '↑ ↓ to move · Enter to choose · Esc to close',
  // A tag's description: hover, its ⓘ or a long press.
  aboutTag: (tag: string) => `What ${tag} means`,
  closeAbout: 'Close',
  findings: {
    unknown_path: 'No longer in the qualifications topology: take it away.',
    unknown_tag: 'No longer in this group: take it away.',
    retired: 'Retired: it can no longer be chosen.',
    not_opened: 'Its position or skill is not held any more: take it away.',
    duplicate: 'Chosen twice.',
    record_missing: 'Not in a record.',
    record_unexpected: 'Not in a record group.',
    role_missing: 'Choose Main or Additional.',
    role_unexpected: 'Only a position is Main or Additional.',
    main_missing: 'Choose one position as Main.',
    main_twice: 'Only one position can be Main.',
    too_many: 'Choose only one.',
    too_few: 'Choose at least one.',
  },
  warnings: {
    no_position: 'No position recorded. You can still save.',
    welder_without_welding: 'A Welder has no Welding Capability recorded. You can still save.',
  },
  // Choices a newer version took away (unknown_path, unknown_tag, not_opened, or in a retired group): only taking them away saves the card.
  staleTitle: 'No longer in the qualifications topology',
  staleHint: 'A newer version took these choices away. Take them away to save the card.',
  takeAway: 'Take away',
  takeAwayOf: (choice: string) => `Take away ${choice}`,
  fixBeforeSaving: 'Fix the choices marked in red before saving.',
}

export type CardText = typeof en

const lt: CardText = {
  main: 'Pagrindinė',
  additional: 'Papildoma',
  retired: 'Nebenaudojama',
  hint: 'Įveskite žymą arba sąrašo pavadinimą, kad pereitumėte į kitą sąrašą. Pirmoji pozicija – pagrindinė.',
  filterHint: 'Įveskite žymą arba sąrašo pavadinimą, kad pereitumėte į kitą sąrašą. Kiekviena kortelė – viena sąlyga.',
  undo: 'Atšaukti paskutinį keitimą',
  startOver: 'Pradėti iš naujo',
  noCards: 'Dar nieko nepasirinkta. Įveskite poziciją.',
  lists: 'Sąrašai',
  allTags: 'Visos žymos',
  tagsFor: (part) => `Žymos: ${part}`,
  addTagTo: (part) => `Pridėti žymą: ${part}`,
  addTagPlaceholder: 'Įveskite žymą…',
  moveUp: (position) => `Perkelti aukštyn: ${position}`,
  moveDown: (position) => `Perkelti žemyn: ${position}`,
  remove: (part) => `Pašalinti: ${part}`,
  removeChip: (tag, from) => `Pašalinti ${tag} iš ${from}`,
  openList: 'atverti sąrašą',
  replaces: (tag) => `vietoj ${tag}`,
  required: 'privaloma',
  stillRequired: (groups) => `Privaloma · ${groups}`,
  noMatch: (typed) => `Nė viena žyma neatitinka „${typed}“.`,
  allChosen: 'Visos čia esančios žymos pasirinktos.',
  tagsFound: (n) => `Žymų: ${n}`,
  keys: '↑ ↓ judėti · Enter pasirinkti · Esc uždaryti',
  aboutTag: (tag) => `Ką reiškia ${tag}`,
  closeAbout: 'Uždaryti',
  findings: {
    unknown_path: 'Kvalifikacijų topologijoje nebėra: pašalinkite.',
    unknown_tag: 'Šioje grupėje nebėra: pašalinkite.',
    retired: 'Nebenaudojama: jos nebegalima pasirinkti.',
    not_opened: 'Jos pozicijos ar įgūdžio nebėra: pašalinkite.',
    duplicate: 'Pasirinkta du kartus.',
    record_missing: 'Ne įraše.',
    record_unexpected: 'Ne įrašų grupėje.',
    role_missing: 'Pasirinkite: pagrindinė ar papildoma.',
    role_unexpected: 'Pagrindinė ar papildoma gali būti tik pozicija.',
    main_missing: 'Pasirinkite vieną pagrindinę poziciją.',
    main_twice: 'Pagrindinė gali būti tik viena pozicija.',
    too_many: 'Pasirinkite tik vieną.',
    too_few: 'Pasirinkite bent vieną.',
  },
  warnings: {
    no_position: 'Pozicijos neįrašytos. Išsaugoti vis tiek galima.',
    welder_without_welding: 'Suvirintojui neįrašytas suvirinimo gebėjimas. Išsaugoti vis tiek galima.',
  },
  staleTitle: 'Kvalifikacijų topologijoje nebėra',
  staleHint: 'Naujesnė versija šiuos pasirinkimus panaikino. Pašalinkite juos, kad galėtumėte išsaugoti kortelę.',
  takeAway: 'Pašalinti',
  takeAwayOf: (choice) => `Pašalinti: ${choice}`,
  fixBeforeSaving: 'Prieš išsaugodami pataisykite raudonai pažymėtus pasirinkimus.',
}

const ru: CardText = {
  main: 'Основная',
  additional: 'Дополнительная',
  retired: 'Выведена',
  hint: 'Введите метку или название списка, чтобы перейти к нему. Первая позиция — основная.',
  filterHint: 'Введите метку или название списка, чтобы перейти к нему. Каждая карточка — одно условие.',
  undo: 'Отменить последнее изменение',
  startOver: 'Начать заново',
  noCards: 'Пока ничего не выбрано. Введите позицию.',
  lists: 'Списки',
  allTags: 'Все метки',
  tagsFor: (part) => `Метки: ${part}`,
  addTagTo: (part) => `Добавить метку: ${part}`,
  addTagPlaceholder: 'Введите метку…',
  moveUp: (position) => `Переместить вверх: ${position}`,
  moveDown: (position) => `Переместить вниз: ${position}`,
  remove: (part) => `Удалить: ${part}`,
  removeChip: (tag, from) => `Удалить ${tag} из ${from}`,
  openList: 'открыть список',
  replaces: (tag) => `вместо ${tag}`,
  required: 'обязательно',
  stillRequired: (groups) => `Обязательно · ${groups}`,
  noMatch: (typed) => `Ни одна метка не подходит к «${typed}».`,
  allChosen: 'Все метки здесь выбраны.',
  tagsFound: (n) => `Меток: ${n}`,
  keys: '↑ ↓ перемещение · Enter выбрать · Esc закрыть',
  aboutTag: (tag) => `Что значит ${tag}`,
  closeAbout: 'Закрыть',
  findings: {
    unknown_path: 'Больше нет в топологии квалификаций: снимите выбор.',
    unknown_tag: 'Больше нет в этой группе: снимите выбор.',
    retired: 'Выведена: её больше нельзя выбрать.',
    not_opened: 'Её позиции или навыка больше нет: снимите выбор.',
    duplicate: 'Выбрано дважды.',
    record_missing: 'Не в записи.',
    record_unexpected: 'Не в группе записей.',
    role_missing: 'Выберите: основная или дополнительная.',
    role_unexpected: 'Основной или дополнительной может быть только позиция.',
    main_missing: 'Выберите одну основную позицию.',
    main_twice: 'Основной может быть только одна позиция.',
    too_many: 'Выберите только одну.',
    too_few: 'Выберите хотя бы одну.',
  },
  warnings: {
    no_position: 'Позиции не записаны. Сохранить всё равно можно.',
    welder_without_welding: 'У сварщика не записан сварочный навык. Сохранить всё равно можно.',
  },
  staleTitle: 'Больше нет в топологии квалификаций',
  staleHint: 'Более новая версия убрала этот выбор. Снимите его, чтобы сохранить карточку.',
  takeAway: 'Снять',
  takeAwayOf: (choice) => `Снять: ${choice}`,
  fixBeforeSaving: 'Перед сохранением исправьте выбор, отмеченный красным.',
}

export const dictionaries: Record<'en' | 'lt' | 'ru', CardText> = { en, lt, ru }

/** The card's words in the language in use. Never read at module level. */
export const cardText = localized(dictionaries)

/** Main and Additional in the language in use, as @ppe/topology's compactLines takes them. */
export const roleWords = () => ({ main: cardText().main, additional: cardText().additional })

/** What a problem or a warning says. */
export function findingText(f: TopologyFinding): string {
  const w = cardText()
  return f.code === 'no_position' || f.code === 'welder_without_welding' ? w.warnings[f.code] : w.findings[f.code]
}
