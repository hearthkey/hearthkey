/**
* | output |
* | --- |
* | "The server is temporarily unavailable ({reason}). Try again shortly." |
*
* @param {Error_UnavailableInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const error_unavailable: ((inputs: Error_UnavailableInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Error_UnavailableInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Error_UnavailableInputs = {
    reason: NonNullable<unknown>;
};
