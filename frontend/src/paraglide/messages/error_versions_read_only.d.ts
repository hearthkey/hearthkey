/**
* | output |
* | --- |
* | "Earlier versions cannot be changed." |
*
* @param {Error_Versions_Read_OnlyInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const error_versions_read_only: ((inputs?: Error_Versions_Read_OnlyInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Error_Versions_Read_OnlyInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Error_Versions_Read_OnlyInputs = {};
