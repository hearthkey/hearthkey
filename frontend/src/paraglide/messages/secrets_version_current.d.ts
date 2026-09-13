/**
* | output |
* | --- |
* | "current" |
*
* @param {Secrets_Version_CurrentInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const secrets_version_current: ((inputs?: Secrets_Version_CurrentInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Secrets_Version_CurrentInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Secrets_Version_CurrentInputs = {};
