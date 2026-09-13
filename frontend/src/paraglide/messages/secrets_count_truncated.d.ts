/**
* | output |
* | --- |
* | "{limit}+ keys" |
*
* @param {Secrets_Count_TruncatedInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const secrets_count_truncated: ((inputs: Secrets_Count_TruncatedInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Secrets_Count_TruncatedInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Secrets_Count_TruncatedInputs = {
    limit: NonNullable<unknown>;
};
