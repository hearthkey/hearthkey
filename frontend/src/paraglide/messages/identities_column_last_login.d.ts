/**
* | output |
* | --- |
* | "Last login" |
*
* @param {Identities_Column_Last_LoginInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const identities_column_last_login: ((inputs?: Identities_Column_Last_LoginInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Identities_Column_Last_LoginInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Identities_Column_Last_LoginInputs = {};
