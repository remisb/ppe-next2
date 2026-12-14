import { plural } from '@ppe/i18n'

/** Migris: a person's application to Lithuania's migration information system (WARE-70; components/migris.tsx). */
export const migris = {
  // The tag, the same in every language.
  tag: 'Migris',
  notSubmitted: 'Not submitted to Migris.',
  submittedOn: 'Submitted to Migris',
  respondedOn: 'Migris answered',
  status: 'Status',
  notes: 'Notes',
  // The Employees list's Migris tab (WARE-72).
  tabHelp: {
    body: "People waiting for Migris's answer, and people whose permit ends within 60 days or has ended. The most urgent first: permits ending, the soonest end first, then the longest waiting.",
    note: 'A person leaves the tab once the answer is recorded with Update Migris… (Approved or Rejected, and the day Migris answered), and once submitted again for an extension.',
  },
  noneInTab: 'No one is waiting for Migris, and no permit is ending.',
  mostUrgentFirst: 'Most urgent first',
  // The tag while waiting (Dormantas, WARE-73): the weeks since submitting, in 0.5 steps.
  weeks: (n: number) => plural(n, { one: '# wk', other: '# wk' }),
  waitingFor: 'Waiting',
  decisionOn: 'Indicative decision',
  late: 'Late',
  lateUnderHalf: 'under 0.5 wk',
  // The permit's last day (WARE-73), and the tag once it is near or past.
  validUntil: 'Valid until',
  validUntilHint: "The permit's last day. Submitting again keeps it until a new approval.",
  validUntilBeforeAnswer: 'The permit cannot end before the answer came.',
  ends: (day: string) => `Migris: ends ${day}`,
  ended: (day: string) => `Migris: ended ${day}`,
  // Needs attention on the employee's Overview.
  permitEnds: (day: string) => `Migris permit ends on ${day}`,
  permitEnded: (day: string) => `Migris permit ended on ${day}`,
  permitHint: 'Submit them for Migris again for an extension.',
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
