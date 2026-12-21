import type { qualifications as en } from '../en/qualifications'

/** Asmens kvalifikacijos (ADR 0011, WARE-77). */
export const qualifications: typeof en = {
  title: 'Kvalifikacijos',
  description: 'Pozicijos, lygiai, suvirinimo gebėjimai ir kiti įgūdžiai, pasirenkami iš kvalifikacijų topologijos.',
  none: 'Kvalifikacijų neįrašyta.',
  edit: 'Keisti kvalifikacijas…',
  editTitle: (name) => `Keisti kvalifikacijas: ${name}`,
  editDescription: 'Pozicija rodo tik savo grupes; pašalinus pasirinkimą, pašalinami ir po juo esantys.',
  saved: (name) => `${name} kvalifikacijos išsaugotos.`,
  filter: (n) => (n === 0 ? 'Kvalifikacijos' : `Kvalifikacijos (${n})`),
  filterTitle: 'Filtruoti pagal kvalifikacijas',
  filterDescription: 'Rodomas asmuo, turintis bent vieną čia pasirinktą žymą. Suvirinimo gebėjimo žymos tikrinamos kartu, viename įraše.',
  inOneRecord: 'tikrinama viename įraše',
  clearFilter: 'Išvalyti',
  done: 'Baigta',
  exportColumn: 'Kvalifikacijos',
  needsFixing: 'Kvalifikacijos pažeidžia taisyklę, pakeistą po jų išsaugojimo.',
  needsFixingHint: 'Ką pakeisti, rodo „Keisti kvalifikacijas…“.',
  topologyChanged: (n: number) => `Kol redagavote, kvalifikacijų topologija pasikeitė į ${n} versiją. Jūsų pasirinkimai išlikę: pataisykite pažymėtus ir išsaugokite.`,
}
