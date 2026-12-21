import type { TopologyFinding } from '@ppe/api-client'
import { localized } from '@ppe/i18n'

/** The card's words (ADR 0011): the editor's, shared by the staff app and Administration's preview. */
const en = {
  // A position's role.
  main: 'Main',
  additional: 'Additional',
  notHeld: 'Not held',
  roleOf: (position: string) => `${position}: not held, Main or Additional`,
  // A group's rule, after its name.
  one: 'choose one',
  many: 'any',
  atLeast: (n: number) => (n === 1 ? 'at least one' : `at least ${n}`),
  retired: 'Retired',
  // Records of a record group (Welding Capability).
  add: (group: string) => `Add ${group}`,
  recordN: (n: number) => `Record ${n}`,
  removeRecord: (n: number) => `Remove record ${n}`,
  noRecords: 'None recorded.',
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
  // Choices a newer version took away (unknown_path, unknown_tag, not_opened): only taking them away saves the card.
  staleTitle: 'No longer in the qualifications topology',
  staleHint: 'A newer version took these choices away. Take them away to save the card.',
  takeAway: 'Take away',
  takeAwayOf: (choice: string) => `Take away ${choice}`,
  fixBeforeSaving: 'Fix the choices marked in red before saving.',
  // Add a tag: the tags still to choose in one part of the card (a position, a record, Other Skills), found by typing.
  addTagTo: (part: string) => `Add a tag to ${part}`,
  addTagPlaceholder: 'Search tags by name or group',
  required: 'required',
  stillRequired: (groups: string) => `Still required: ${groups}`,
  noMatch: (typed: string) => `No tag matches “${typed}”.`,
  allChosen: 'Every tag here is chosen.',
  tagsFound: (n: number) => (n === 1 ? '1 tag' : `${n} tags`),
}

export type CardText = typeof en

const lt: CardText = {
  main: 'Pagrindinė',
  additional: 'Papildoma',
  notHeld: 'Nėra',
  roleOf: (position) => `${position}: nėra, pagrindinė ar papildoma`,
  one: 'pasirinkite vieną',
  many: 'bet kiek',
  atLeast: (n) => (n === 1 ? 'bent vieną' : `bent ${n}`),
  retired: 'Nebenaudojama',
  add: (group) => `Pridėti: ${group}`,
  recordN: (n) => `Įrašas ${n}`,
  removeRecord: (n) => `Pašalinti įrašą ${n}`,
  noRecords: 'Neįrašyta.',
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
  addTagTo: (part) => `Pridėti žymą: ${part}`,
  addTagPlaceholder: 'Ieškoti žymų pagal pavadinimą ar grupę',
  required: 'privaloma',
  stillRequired: (groups) => `Dar privaloma: ${groups}`,
  noMatch: (typed) => `Nė viena žyma neatitinka „${typed}“.`,
  allChosen: 'Visos čia esančios žymos pasirinktos.',
  tagsFound: (n) => `Žymų: ${n}`,
}

const ru: CardText = {
  main: 'Основная',
  additional: 'Дополнительная',
  notHeld: 'Нет',
  roleOf: (position) => `${position}: нет, основная или дополнительная`,
  one: 'выберите одну',
  many: 'любые',
  atLeast: (n) => (n === 1 ? 'хотя бы одну' : `не меньше ${n}`),
  retired: 'Выведена',
  add: (group) => `Добавить: ${group}`,
  recordN: (n) => `Запись ${n}`,
  removeRecord: (n) => `Удалить запись ${n}`,
  noRecords: 'Не записано.',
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
  addTagTo: (part) => `Добавить метку: ${part}`,
  addTagPlaceholder: 'Поиск меток по названию или группе',
  required: 'обязательно',
  stillRequired: (groups) => `Ещё обязательно: ${groups}`,
  noMatch: (typed) => `Ни одна метка не подходит к «${typed}».`,
  allChosen: 'Все метки здесь выбраны.',
  tagsFound: (n) => `Меток: ${n}`,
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
