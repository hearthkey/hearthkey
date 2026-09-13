/**
* | output |
* | --- |
* | "The command line is signed in and has carried on." |
*
* @param {Cli_Login_Delivered_IntroInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const cli_login_delivered_intro: ((inputs?: Cli_Login_Delivered_IntroInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Cli_Login_Delivered_IntroInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Cli_Login_Delivered_IntroInputs = {};
