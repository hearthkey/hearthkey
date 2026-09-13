/**
* | output |
* | --- |
* | "Client id" |
*
* @param {Identities_Column_Client_IdInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const identities_column_client_id: ((inputs?: Identities_Column_Client_IdInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Identities_Column_Client_IdInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Identities_Column_Client_IdInputs = {};
