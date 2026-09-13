/**
* | output |
* | --- |
* | "deleted user" |
*
* @param {Secrets_Version_Deleted_UserInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const secrets_version_deleted_user: ((inputs?: Secrets_Version_Deleted_UserInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Secrets_Version_Deleted_UserInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Secrets_Version_Deleted_UserInputs = {};
