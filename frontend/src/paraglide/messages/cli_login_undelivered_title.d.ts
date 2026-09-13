/**
* | output |
* | --- |
* | "Approved, but your terminal could not be reached" |
*
* @param {Cli_Login_Undelivered_TitleInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const cli_login_undelivered_title: ((inputs?: Cli_Login_Undelivered_TitleInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Cli_Login_Undelivered_TitleInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Cli_Login_Undelivered_TitleInputs = {};
