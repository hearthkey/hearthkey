/**
* | output |
* | --- |
* | "A command line asked to sign in as you. Approve it only if you just ran the login command yourself." |
*
* @param {Cli_Login_IntroInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const cli_login_intro: ((inputs?: Cli_Login_IntroInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Cli_Login_IntroInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Cli_Login_IntroInputs = {};
