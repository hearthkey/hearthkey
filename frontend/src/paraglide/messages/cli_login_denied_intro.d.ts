/**
* | output |
* | --- |
* | "The terminal was told no. Nothing was signed in." |
*
* @param {Cli_Login_Denied_IntroInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const cli_login_denied_intro: ((inputs?: Cli_Login_Denied_IntroInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Cli_Login_Denied_IntroInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Cli_Login_Denied_IntroInputs = {};
