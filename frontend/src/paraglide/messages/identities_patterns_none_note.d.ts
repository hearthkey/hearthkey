/**
* | output |
* | --- |
* | "With no patterns the identity can sign in but read nothing. Patterns can be changed later." |
*
* @param {Identities_Patterns_None_NoteInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const identities_patterns_none_note: ((inputs?: Identities_Patterns_None_NoteInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Identities_Patterns_None_NoteInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Identities_Patterns_None_NoteInputs = {};
