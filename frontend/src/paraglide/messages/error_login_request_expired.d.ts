/**
* | output |
* | --- |
* | "That login request has expired. Run the login command again in your terminal to get a fresh link." |
*
* @param {Error_Login_Request_ExpiredInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const error_login_request_expired: ((inputs?: Error_Login_Request_ExpiredInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Error_Login_Request_ExpiredInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Error_Login_Request_ExpiredInputs = {};
