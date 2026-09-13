/**
* | output |
* | --- |
* | "Server status…" |
*
* @param {Account_Server_StatusInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const account_server_status: ((inputs?: Account_Server_StatusInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Account_Server_StatusInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Account_Server_StatusInputs = {};
