/**
* | n | output |
* | --- | --- |
* | "one" | "{count} key" |
* | "other" | "{count} keys" |
*
* @param {Secrets_CountInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const secrets_count: ((inputs: Secrets_CountInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Secrets_CountInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Secrets_CountInputs = {
    count: NonNullable<unknown>;
};
