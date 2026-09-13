/**
* | output |
* | --- |
* | "A password is {min} to {max} characters." |
*
* @param {Error_Password_WeakInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const error_password_weak: ((inputs: Error_Password_WeakInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Error_Password_WeakInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Error_Password_WeakInputs = {
    min: NonNullable<unknown>;
    max: NonNullable<unknown>;
};
