/** Migris: a person's application to Lithuania's migration information system (WARE-70; components/migris.tsx). */
export const migris = {
  // The tag; once submitted, the day follows it ("Migris 1 Dec 2026"), the same in every language.
  tag: 'Migris',
  notSubmitted: 'Not submitted to Migris.',
  submittedOn: 'Submitted to Migris',
  respondedOn: 'Migris answered',
  status: 'Status',
  notes: 'Notes',
  statuses: { waiting: 'Waiting', approved: 'Approved', rejected: 'Rejected' },
  // Actions ▾ and the sheets.
  submit: 'Submit for Migris…',
  update: 'Update Migris…',
  submitTitle: (name: string) => `Submit for Migris: ${name}`,
  submitDescription: 'The day the documents were submitted to Migris. The status becomes Waiting.',
  resubmitDescription: (day: string) => `Submitted on ${day} already. Submitting again starts over: the status becomes Waiting and the answer is cleared.`,
  submitButton: 'Submit',
  updateTitle: (name: string) => `Update Migris: ${name}`,
  updateDescription: (day: string) => `Migris's answer to the documents submitted on ${day}.`,
  respondedOnHint: 'Leave empty while there is no answer.',
  enterSubmitted: 'Enter the day the documents were submitted.',
  answerBeforeSubmitted: 'The answer cannot come before the submission.',
  submitted: (name: string) => `${name} submitted for Migris.`,
  updated: (name: string) => `Migris updated for ${name}.`,
}

export type MigrisText = typeof migris
