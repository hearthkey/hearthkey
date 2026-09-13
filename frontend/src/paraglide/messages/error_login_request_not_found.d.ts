/**
* | output |
* | --- |
* | "There is no such login request. Run the login command again in your terminal to get a fresh link." |
*
* @param {Error_Login_Request_Not_FoundInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const error_login_request_not_found: ((inputs?: Error_Login_Request_Not_FoundInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Error_Login_Request_Not_FoundInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Error_Login_Request_Not_FoundInputs = {};
