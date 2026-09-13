/**
* | output |
* | --- |
* | "Return to your terminal" |
*
* @param {Cli_Login_Delivered_TitleInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const cli_login_delivered_title: ((inputs?: Cli_Login_Delivered_TitleInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Cli_Login_Delivered_TitleInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Cli_Login_Delivered_TitleInputs = {};
