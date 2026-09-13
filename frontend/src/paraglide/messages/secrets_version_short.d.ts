/**
* | output |
* | --- |
* | "v{version}" |
*
* @param {Secrets_Version_ShortInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const secrets_version_short: ((inputs: Secrets_Version_ShortInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Secrets_Version_ShortInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Secrets_Version_ShortInputs = {
    version: NonNullable<unknown>;
};
