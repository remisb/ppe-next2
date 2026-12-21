/** A person's qualifications (ADR 0011, WARE-77; components/qualifications.tsx). */
export const qualifications = {
  title: 'Qualifications',
  description: 'Positions, levels, welding capabilities and other skills, chosen from the qualifications topology.',
  none: 'No qualifications recorded.',
  edit: 'Edit Qualifications…',
  editTitle: (name: string) => `Edit Qualifications: ${name}`,
  editDescription: 'A position shows only its own groups; taking a choice away takes the choices under it.',
  saved: (name: string) => `${name}’s qualifications saved.`,
  // The Employees list (WARE-78): its filter and Export's column.
  filter: (n: number) => (n === 0 ? 'Qualifications' : `Qualifications (${n})`),
  filterTitle: 'Filter by qualifications',
  filterDescription: 'A person holding any tag chosen here is shown. The tags chosen under Welding Capability are matched together, inside one record.',
  inOneRecord: 'matched inside one record',
  clearFilter: 'Clear',
  done: 'Done',
  exportColumn: 'Qualifications',
  // Needs attention: a rule tightened since the card was saved (ADR 0011 decision 10).
  needsFixing: 'The qualifications break a rule changed since they were saved.',
  needsFixingHint: 'Edit Qualifications… shows what to change.',
  // A version published while the card was open: the save was refused, the card is built from the newest version, the choices kept.
  topologyChanged: (n: number) => `The qualifications topology changed to version ${n} while you were editing. Your choices are kept: fix the ones marked, then save.`,
}
