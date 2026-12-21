/**
 * A person's qualifications card (ADR 0011), shared by the staff app's
 * Qualifications tab and Administration's card preview: one box to type tags
 * in, built from a topology version, and its words in the language in use.
 */
export { QualificationPicker, type QualificationPickerProps, Warnings } from './picker.tsx'
export { type CardText, cardText, dictionaries, findingText, roleWords } from './text.ts'
