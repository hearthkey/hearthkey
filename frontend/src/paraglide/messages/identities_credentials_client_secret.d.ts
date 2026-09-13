/**
* | output |
* | --- |
* | "Client secret" |
*
* @param {Identities_Credentials_Client_SecretInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const identities_credentials_client_secret: ((inputs?: Identities_Credentials_Client_SecretInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Identities_Credentials_Client_SecretInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Identities_Credentials_Client_SecretInputs = {};
