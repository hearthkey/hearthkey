/**
* | output |
* | --- |
* | "deleted identity" |
*
* @param {Secrets_Version_Deleted_IdentityInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const secrets_version_deleted_identity: ((inputs?: Secrets_Version_Deleted_IdentityInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Secrets_Version_Deleted_IdentityInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Secrets_Version_Deleted_IdentityInputs = {};
