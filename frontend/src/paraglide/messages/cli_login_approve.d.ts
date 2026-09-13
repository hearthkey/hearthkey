/**
* | output |
* | --- |
* | "Approve" |
*
* @param {Cli_Login_ApproveInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const cli_login_approve: ((inputs?: Cli_Login_ApproveInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Cli_Login_ApproveInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Cli_Login_ApproveInputs = {};
