/**
 * A person's qualifications card (ADR 0011), shared by the staff app's Edit
 * Qualifications and Administration's card preview: the editor built from a
 * topology version, and its words in the language in use.
 */
export { CardEditor, type CardEditorProps, Warnings } from './card-editor.tsx'
export { type CardText, cardText, dictionaries, findingText, roleWords } from './text.ts'
