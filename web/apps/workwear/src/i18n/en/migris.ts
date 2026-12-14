/** Migris: a person's application to Lithuania's migration information system (WARE-70; components/migris.tsx). */
export const migris = {
  // The tag; once submitted, the day follows it ("Migris 1 Dec 2026"), the same in every language.
  tag: 'Migris',
  notSubmitted: 'Not submitted to Migris.',
  submittedOn: 'Submitted to Migris',
  respondedOn: 'Migris answered',
  status: 'Status',
  notes: 'Notes',
  // The Employees list's Migris tab (WARE-72).
  tabHelp: {
    body: 'People whose documents were submitted to Migris and who are waiting for its answer, the longest waiting first.',
    note: 'A person leaves the tab once the answer is recorded with Update Migris…: Approved or Rejected, and the day Migris answered.',
  },
  noneInTab: 'No one is waiting for Migris.',
  oldestFirst: 'Oldest submission first',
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
