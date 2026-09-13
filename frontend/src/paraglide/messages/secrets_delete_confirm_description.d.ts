/**
* | output |
* | --- |
* | "Anything reading it stops getting a value. Its history stays until the key is created again." |
*
* @param {Secrets_Delete_Confirm_DescriptionInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const secrets_delete_confirm_description: ((inputs?: Secrets_Delete_Confirm_DescriptionInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Secrets_Delete_Confirm_DescriptionInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Secrets_Delete_Confirm_DescriptionInputs = {};
