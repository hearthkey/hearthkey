/**
* | output |
* | --- |
* | "Showing the first {limit} keys. A longer prefix reaches the rest." |
*
* @param {Secrets_Showing_FirstInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const secrets_showing_first: ((inputs: Secrets_Showing_FirstInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Secrets_Showing_FirstInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Secrets_Showing_FirstInputs = {
    limit: NonNullable<unknown>;
};
