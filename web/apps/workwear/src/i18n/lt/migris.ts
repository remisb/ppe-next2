import type { MigrisText } from '../en/migris'

/** Migris: žmogaus prašymas Lietuvos migracijos informacinėje sistemoje. */
export const migris: MigrisText = {
  tag: 'Migris',
  notSubmitted: 'Nepateikta į Migris.',
  submittedOn: 'Pateikta į Migris',
  respondedOn: 'Migris atsakė',
  status: 'Būsena',
  notes: 'Pastabos',
  tabHelp: {
    body: 'Žmonės, kurių dokumentai pateikti į Migris ir kurie laukia atsakymo; ilgiausiai laukiantys pirmi.',
    note: 'Žmogus iš skirtuko dingsta, kai su „Atnaujinti Migris…“ įrašomas atsakymas: Patvirtinta arba Atmesta ir Migris atsakymo diena.',
  },
  noneInTab: 'Niekas nelaukia Migris atsakymo.',
  oldestFirst: 'Seniausiai pateikti pirmi',
  statuses: { waiting: 'Laukiama', approved: 'Patvirtinta', rejected: 'Atmesta' },
  submit: 'Pateikti į Migris…',
  update: 'Atnaujinti Migris…',
  submitTitle: (name: string) => `Pateikti į Migris: ${name}`,
  submitDescription: 'Diena, kai dokumentai pateikti į Migris. Būsena tampa „Laukiama“.',
  resubmitDescription: (day: string) => `Jau pateikta ${day}. Pateikus dar kartą viskas pradedama iš naujo: būsena tampa „Laukiama“, atsakymas išvalomas.`,
  submitButton: 'Pateikti',
  updateTitle: (name: string) => `Atnaujinti Migris: ${name}`,
  updateDescription: (day: string) => `Migris atsakymas dėl ${day} pateiktų dokumentų.`,
  respondedOnHint: 'Palikite tuščią, kol atsakymo nėra.',
  enterSubmitted: 'Įveskite dieną, kai dokumentai pateikti.',
  answerBeforeSubmitted: 'Atsakymas negali būti ankstesnis už pateikimą.',
  submitted: (name: string) => `${name}: pateikta į Migris.`,
  updated: (name: string) => `${name}: Migris atnaujinta.`,
}
