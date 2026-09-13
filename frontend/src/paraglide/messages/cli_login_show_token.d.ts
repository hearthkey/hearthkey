/**
* | output |
* | --- |
* | "Show the token" |
*
* @param {Cli_Login_Show_TokenInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const cli_login_show_token: ((inputs?: Cli_Login_Show_TokenInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Cli_Login_Show_TokenInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Cli_Login_Show_TokenInputs = {};
