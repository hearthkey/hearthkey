/**
* | output |
* | --- |
* | "The current client secret stops working at once and a new one is shown to you once. Tokens it already holds keep working for up to an hour." |
*
* @param {Identities_Rotate_Confirm_DescriptionInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const identities_rotate_confirm_description: ((inputs?: Identities_Rotate_Confirm_DescriptionInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Identities_Rotate_Confirm_DescriptionInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Identities_Rotate_Confirm_DescriptionInputs = {};
