/**
* | output |
* | --- |
* | "Terminal" |
*
* @param {Cli_Login_TerminalInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const cli_login_terminal: ((inputs?: Cli_Login_TerminalInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Cli_Login_TerminalInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Cli_Login_TerminalInputs = {};
