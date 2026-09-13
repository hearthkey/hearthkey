/**
* | output |
* | --- |
* | "Click to load and edit the current value." |
*
* @param {Secret_Field_Click_To_LoadInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const secret_field_click_to_load: ((inputs?: Secret_Field_Click_To_LoadInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Secret_Field_Click_To_LoadInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Secret_Field_Click_To_LoadInputs = {};
