/**
* | output |
* | --- |
* | "Deny" |
*
* @param {Cli_Login_DenyInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const cli_login_deny: ((inputs?: Cli_Login_DenyInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Cli_Login_DenyInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Cli_Login_DenyInputs = {};
