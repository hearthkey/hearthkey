/**
* | output |
* | --- |
* | "Only a signed-in person can do that." |
*
* @param {Error_User_Session_RequiredInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const error_user_session_required: ((inputs?: Error_User_Session_RequiredInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Error_User_Session_RequiredInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Error_User_Session_RequiredInputs = {};
