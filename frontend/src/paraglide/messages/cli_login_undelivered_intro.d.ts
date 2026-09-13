/**
* | output |
* | --- |
* | "That is expected when the command line runs on another machine. It will collect this sign-in from the server by itself within a few seconds. If it does not, ..." |
*
* @param {Cli_Login_Undelivered_IntroInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const cli_login_undelivered_intro: ((inputs?: Cli_Login_Undelivered_IntroInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Cli_Login_Undelivered_IntroInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Cli_Login_Undelivered_IntroInputs = {};
