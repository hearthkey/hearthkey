/**
* | output |
* | --- |
* | "Authorize a terminal" |
*
* @param {Cli_Login_CrumbInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const cli_login_crumb: ((inputs?: Cli_Login_CrumbInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Cli_Login_CrumbInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Cli_Login_CrumbInputs = {};
