/**
* | output |
* | --- |
* | "The current password is incorrect." |
*
* @param {Error_Current_Password_IncorrectInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const error_current_password_incorrect: ((inputs?: Error_Current_Password_IncorrectInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Error_Current_Password_IncorrectInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Error_Current_Password_IncorrectInputs = {};
