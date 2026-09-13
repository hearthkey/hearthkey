/**
* | output |
* | --- |
* | "Copy the client secret now. It is shown only this once; the server keeps a hash. If it is lost, rotate the identity to get a new one." |
*
* @param {Identities_Credentials_DescriptionInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const identities_credentials_description: ((inputs?: Identities_Credentials_DescriptionInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Identities_Credentials_DescriptionInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Identities_Credentials_DescriptionInputs = {};
