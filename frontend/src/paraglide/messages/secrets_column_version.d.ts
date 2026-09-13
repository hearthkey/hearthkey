/**
* | output |
* | --- |
* | "Version" |
*
* @param {Secrets_Column_VersionInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const secrets_column_version: ((inputs?: Secrets_Column_VersionInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Secrets_Column_VersionInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Secrets_Column_VersionInputs = {};
