/**
* | output |
* | --- |
* | "Identities" |
*
* @param {Shell_Nav_IdentitiesInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const shell_nav_identities: ((inputs?: Shell_Nav_IdentitiesInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Shell_Nav_IdentitiesInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Shell_Nav_IdentitiesInputs = {};
