/**
* | n | output |
* | --- | --- |
* | "one" | "{count} version" |
* | "other" | "{count} versions" |
*
* @param {Secrets_Version_CountInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const secrets_version_count: ((inputs: Secrets_Version_CountInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Secrets_Version_CountInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Secrets_Version_CountInputs = {
    count: NonNullable<unknown>;
};
