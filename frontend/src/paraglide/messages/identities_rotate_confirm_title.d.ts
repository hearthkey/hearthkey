/**
* | output |
* | --- |
* | "Rotate the secret for <name>{name}</name>?" |
*
* @param {Identities_Rotate_Confirm_TitleInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const identities_rotate_confirm_title: ((inputs: Identities_Rotate_Confirm_TitleInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Identities_Rotate_Confirm_TitleInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Identities_Rotate_Confirm_TitleInputs = {
    name: NonNullable<unknown>;
};
