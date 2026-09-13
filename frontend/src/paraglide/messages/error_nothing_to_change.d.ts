/**
* | output |
* | --- |
* | "Nothing to change: give a name, allow patterns, or both." |
*
* @param {Error_Nothing_To_ChangeInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const error_nothing_to_change: ((inputs?: Error_Nothing_To_ChangeInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Error_Nothing_To_ChangeInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Error_Nothing_To_ChangeInputs = {};
