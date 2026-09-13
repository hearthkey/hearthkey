/**
* | output |
* | --- |
* | "Keys are at most {max} characters." |
*
* @param {Error_Key_Too_LongInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const error_key_too_long: ((inputs: Error_Key_Too_LongInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Error_Key_Too_LongInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Error_Key_Too_LongInputs = {
    max: NonNullable<unknown>;
};
