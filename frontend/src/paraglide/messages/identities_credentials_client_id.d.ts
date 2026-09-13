/**
* | output |
* | --- |
* | "Client id" |
*
* @param {Identities_Credentials_Client_IdInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const identities_credentials_client_id: ((inputs?: Identities_Credentials_Client_IdInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Identities_Credentials_Client_IdInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Identities_Credentials_Client_IdInputs = {};
