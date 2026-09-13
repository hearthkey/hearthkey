/**
* | output |
* | --- |
* | "Updated" |
*
* @param {Secrets_Column_UpdatedInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const secrets_column_updated: ((inputs?: Secrets_Column_UpdatedInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Secrets_Column_UpdatedInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Secrets_Column_UpdatedInputs = {};
