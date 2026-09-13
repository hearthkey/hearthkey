/**
* | output |
* | --- |
* | "Delete <key>{key}</key>?" |
*
* @param {Secrets_Delete_Confirm_TitleInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const secrets_delete_confirm_title: ((inputs: Secrets_Delete_Confirm_TitleInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Secrets_Delete_Confirm_TitleInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Secrets_Delete_Confirm_TitleInputs = {
    key: NonNullable<unknown>;
};
