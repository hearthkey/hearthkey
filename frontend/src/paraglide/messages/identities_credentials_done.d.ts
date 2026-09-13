/**
* | output |
* | --- |
* | "I have saved it" |
*
* @param {Identities_Credentials_DoneInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const identities_credentials_done: ((inputs?: Identities_Credentials_DoneInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Identities_Credentials_DoneInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Identities_Credentials_DoneInputs = {};
