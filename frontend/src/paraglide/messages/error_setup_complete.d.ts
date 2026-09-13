/**
* | output |
* | --- |
* | "The admin account already exists. Sign in instead." |
*
* @param {Error_Setup_CompleteInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const error_setup_complete: ((inputs?: Error_Setup_CompleteInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Error_Setup_CompleteInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Error_Setup_CompleteInputs = {};
