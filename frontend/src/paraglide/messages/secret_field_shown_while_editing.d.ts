/**
* | output |
* | --- |
* | "Shown while you are editing it." |
*
* @param {Secret_Field_Shown_While_EditingInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const secret_field_shown_while_editing: ((inputs?: Secret_Field_Shown_While_EditingInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Secret_Field_Shown_While_EditingInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Secret_Field_Shown_While_EditingInputs = {};
