import type { MigrisText } from '../en/migris'

/** Migris: заявление человека в миграционной информационной системе Литвы. */
export const migris: MigrisText = {
  tag: 'Migris',
  notSubmitted: 'Не подано в Migris.',
  submittedOn: 'Подано в Migris',
  respondedOn: 'Ответ Migris',
  status: 'Статус',
  notes: 'Заметки',
  tabHelp: {
    body: 'Люди, чьи документы поданы в Migris и ждут ответа; дольше всех ждущие первыми.',
    note: 'Человек уходит с вкладки, когда через «Обновить Migris…» записан ответ: Одобрено или Отклонено и день ответа Migris.',
  },
  noneInTab: 'Никто не ждёт ответа Migris.',
  oldestFirst: 'Сначала поданные раньше всех',
  statuses: { waiting: 'Ожидается', approved: 'Одобрено', rejected: 'Отклонено' },
  submit: 'Подать в Migris…',
  update: 'Обновить Migris…',
  submitTitle: (name: string) => `Подать в Migris: ${name}`,
  submitDescription: 'День, когда документы поданы в Migris. Статус становится «Ожидается».',
  resubmitDescription: (day: string) => `Уже подано ${day}. Повторная подача начинает всё заново: статус становится «Ожидается», ответ стирается.`,
  submitButton: 'Подать',
  updateTitle: (name: string) => `Обновить Migris: ${name}`,
  updateDescription: (day: string) => `Ответ Migris на документы, поданные ${day}.`,
  respondedOnHint: 'Оставьте пустым, пока ответа нет.',
  enterSubmitted: 'Введите день, когда документы поданы.',
  answerBeforeSubmitted: 'Ответ не может быть раньше подачи.',
  submitted: (name: string) => `${name}: подано в Migris.`,
  updated: (name: string) => `${name}: Migris обновлено.`,
}
