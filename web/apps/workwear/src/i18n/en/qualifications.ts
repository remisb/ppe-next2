/** A person's qualifications (ADR 0011, WARE-77; components/qualifications.tsx). */
export const qualifications = {
  title: 'Qualifications',
  description: 'Positions, levels, welding capabilities and other skills, chosen from the qualifications topology.',
  none: 'No qualifications recorded.',
  edit: 'Edit Qualifications…',
  editTitle: (name: string) => `Edit Qualifications: ${name}`,
  editDescription: 'A position shows only its own groups; taking a choice away takes the choices under it.',
  saved: (name: string) => `${name}’s qualifications saved.`,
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
  fixBeforeSaving: 'Fix the choices marked in red before saving.',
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
}
