/**
* | output |
* | --- |
* | "Showing the first {limit} keys under that prefix. A longer prefix reaches the rest." |
*
* @param {Secrets_Showing_First_Under_PrefixInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const secrets_showing_first_under_prefix: ((inputs: Secrets_Showing_First_Under_PrefixInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Secrets_Showing_First_Under_PrefixInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Secrets_Showing_First_Under_PrefixInputs = {
    limit: NonNullable<unknown>;
};
