/**
* | output |
* | --- |
* | "Keys are at most {max} characters." |
*
* @param {Secrets_Key_Too_LongInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const secrets_key_too_long: ((inputs: Secrets_Key_Too_LongInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Secrets_Key_Too_LongInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Secrets_Key_Too_LongInputs = {
    max: NonNullable<unknown>;
};
