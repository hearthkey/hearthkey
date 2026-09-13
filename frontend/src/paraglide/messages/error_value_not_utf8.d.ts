/**
* | output |
* | --- |
* | "That value is not valid text." |
*
* @param {Error_Value_Not_Utf8Inputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const error_value_not_utf8: ((inputs?: Error_Value_Not_Utf8Inputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Error_Value_Not_Utf8Inputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Error_Value_Not_Utf8Inputs = {};
