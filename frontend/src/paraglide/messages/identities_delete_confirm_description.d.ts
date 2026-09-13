/**
* | output |
* | --- |
* | "Its tokens are revoked immediately. Anything using its credentials stops working." |
*
* @param {Identities_Delete_Confirm_DescriptionInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const identities_delete_confirm_description: ((inputs?: Identities_Delete_Confirm_DescriptionInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Identities_Delete_Confirm_DescriptionInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Identities_Delete_Confirm_DescriptionInputs = {};
