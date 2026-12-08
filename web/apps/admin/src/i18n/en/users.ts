/** The Users screen (administrators only). Password rules come from account. */
export const users = {
  title: 'Users',
  // Export (lib/users-export.ts): the file's columns beyond the screen's own words.
  exportColumns: { language: 'Language', added: 'Added' },
  onlyAdmins: 'Only administrators can manage users.',
  description: 'Who can sign in, and what they may do. Inactive users cannot sign in; their past work keeps their name.',
  addUser: 'Add User',
  searchPlaceholder: 'Search by name or email',
  searchLabel: 'Search users',
  noMatch: (q: string) => `No users match “${q}”.`,
  noUsers: 'No users yet.',
  show: 'Show',
  allUsers: 'All',
  role: 'Role',
  allRoles: 'All roles',
  noneFiltered: 'No users match these filters.',
  usersWithRole: (role: string) => `Users holding ${role}`,
  name: 'Name',
  email: 'Email',
  roles: 'Roles',
  status: 'Status',
  actions: 'Actions',
  you: 'You',
  editUserLabel: (name: string) => `Edit ${name}`,
  resetPassword: 'Reset password…',
  resetAuthenticator: 'Reset authenticator…',
  changes: 'Changes',

  // The built-in roles, highest first, with what each grants: their names and descriptions never
  // change, so they are translated here (the English is internal/domain/role/builtin.go's too)
  admin: 'Administrator',
  adminGrants: 'Manages users, plus everything a manager can do.',
  manager: 'Manager',
  managerGrants: 'Manages Item Catalogue prices and Item Sets, plus everything the employee role can do.',
  employee: 'Employee',
  employeeGrants: 'Prepares orders and follows them in Orders, manages employees and sizes.',
  equipment: 'Equipment Assignments',
  equipmentGrants: 'Sees Equipment & Furniture: each item and who holds it.',
  testers: 'Testers',
  testersGrants: 'Sees App Launcher’s apps in testing.',
  personnel: 'Personnel Documents',
  personnelGrants: 'Scans, saves and shows identity documents.',
  employment: 'Employment Documents',
  employmentGrants: 'Sees and keeps employment contracts and other sealed employment documents.',

  // Add User / Edit User
  editUser: (name: string) => `Edit User: ${name}`,
  editDescription: 'A role change reaches the user within minutes, without signing in again.',
  addDescription: 'They sign in with this email and password, and can change the password under Account.',
  /** Follows the admin role's description on the admin's own account. */
  adminLocked: ' You cannot remove it from your own account.',
  password: 'Password',
  confirmPassword: 'Confirm password',
  cannotDeactivateOwn: 'You cannot deactivate your own account.',
  inactiveExplained: 'An inactive user cannot sign in, and is signed out on every device within minutes.',
  // An inactive account's badge: what it means, then how to undo it.
  inactiveIssue: { title: 'Cannot sign in.', detail: 'To let them sign in again, open Edit and tick Active.' },
  // The second factor (A12-5c): on, or needed by their roles but not set up yet.
  secondFactor: 'Second factor',
  notSetUp: 'Not set up yet',
  secondFactorOnIssue: { title: 'Signs in with an authenticator app.', detail: 'If they lose their phone and their recovery codes, choose Reset authenticator… under ⋯.' },
  notSetUpIssue: { title: 'Needs a second factor.', detail: 'Their roles need one: they set up an authenticator app at their next sign-in.' },
  confirmResetAuthenticator: (name: string) => `Reset ${name}’s authenticator? They are signed out on every device and set up a new authenticator app at their next sign-in. Their recovery codes stop working.`,
  authenticatorResetFor: (name: string) => `${name}’s authenticator was reset. They set up a new one at their next sign-in.`,
  // Asked first: an account that stops signing in, or loses Administrator.
  confirmDeactivate: (name: string) => `Deactivate ${name}? They will no longer be able to sign in, and are signed out on every device. Their past changes stay.`,
  confirmRemoveAdmin: (name: string) => `Take Administrator away from ${name}? They lose everything it allows, unless another of their roles allows it.`,
  // The status line after a save.
  savedUser: (name: string) => `${name} saved.`,
  addedUser: (name: string) => `${name} added.`,
  deactivatedUser: (name: string) => `${name} saved. They can no longer sign in.`,
  enterName: 'Enter a name.',
  nameTooLong: 'Use at most 200 characters.',
  enterEmail: 'Enter an email address.',
  invalidEmail: 'Enter a valid email address, like name@example.com.',
  chooseRole: 'Choose at least one role.',
  emailTaken: 'Another user already has this email address.',

  // Reset password
  resetTitle: (name: string) => `Reset password: ${name}`,
  resetDescription: 'Give them the new password in person or by phone, not in a chat. They can change it under Account.',
  done: 'Done',
  setPassword: 'Set password',
  passwordChangedFor: (name: string) => `The password for ${name} has been changed.`,
}

export type UsersText = typeof users
