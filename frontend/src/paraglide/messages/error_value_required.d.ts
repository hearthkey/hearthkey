/**
* | output |
* | --- |
* | "A value is required." |
*
* @param {Error_Value_RequiredInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const error_value_required: ((inputs?: Error_Value_RequiredInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Error_Value_RequiredInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Error_Value_RequiredInputs = {};
