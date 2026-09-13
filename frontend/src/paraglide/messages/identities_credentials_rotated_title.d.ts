/**
* | output |
* | --- |
* | "New secret for <name>{name}</name>" |
*
* @param {Identities_Credentials_Rotated_TitleInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const identities_credentials_rotated_title: ((inputs: Identities_Credentials_Rotated_TitleInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Identities_Credentials_Rotated_TitleInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Identities_Credentials_Rotated_TitleInputs = {
    name: NonNullable<unknown>;
};
