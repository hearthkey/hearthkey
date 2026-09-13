/**
* | output |
* | --- |
* | "Values are at most {max} bytes." |
*
* @param {Error_Value_Too_LargeInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const error_value_too_large: ((inputs: Error_Value_Too_LargeInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Error_Value_Too_LargeInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Error_Value_Too_LargeInputs = {
    max: NonNullable<unknown>;
};
