/**
* | output |
* | --- |
* | "Delete <name>{name}</name>?" |
*
* @param {Identities_Delete_Confirm_TitleInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const identities_delete_confirm_title: ((inputs: Identities_Delete_Confirm_TitleInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Identities_Delete_Confirm_TitleInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Identities_Delete_Confirm_TitleInputs = {
    name: NonNullable<unknown>;
};
