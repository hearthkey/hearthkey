/**
* | output |
* | --- |
* | "Something went wrong ({code})." |
*
* @param {Error_Unknown_CodeInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const error_unknown_code: ((inputs: Error_Unknown_CodeInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Error_Unknown_CodeInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Error_Unknown_CodeInputs = {
    code: NonNullable<unknown>;
};
