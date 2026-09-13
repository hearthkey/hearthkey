/**
* | output |
* | --- |
* | "That was too large to send. The limit is {max} bytes." |
*
* @param {Error_Body_Too_LargeInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const error_body_too_large: ((inputs: Error_Body_Too_LargeInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Error_Body_Too_LargeInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Error_Body_Too_LargeInputs = {
    max: NonNullable<unknown>;
};
