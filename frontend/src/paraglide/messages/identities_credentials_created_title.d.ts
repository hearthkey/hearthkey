/**
* | output |
* | --- |
* | "<name>{name}</name> is ready" |
*
* @param {Identities_Credentials_Created_TitleInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const identities_credentials_created_title: ((inputs: Identities_Credentials_Created_TitleInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Identities_Credentials_Created_TitleInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Identities_Credentials_Created_TitleInputs = {
    name: NonNullable<unknown>;
};
