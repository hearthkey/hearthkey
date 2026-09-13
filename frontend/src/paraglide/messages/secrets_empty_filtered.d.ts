/**
* | output |
* | --- |
* | "Nothing under that prefix." |
*
* @param {Secrets_Empty_FilteredInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const secrets_empty_filtered: ((inputs?: Secrets_Empty_FilteredInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Secrets_Empty_FilteredInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Secrets_Empty_FilteredInputs = {};
