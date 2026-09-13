/**
* | output |
* | --- |
* | "Shown until you hide it." |
*
* @param {Secret_Field_Shown_Until_HiddenInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const secret_field_shown_until_hidden: ((inputs?: Secret_Field_Shown_Until_HiddenInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Secret_Field_Shown_Until_HiddenInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Secret_Field_Shown_Until_HiddenInputs = {};
