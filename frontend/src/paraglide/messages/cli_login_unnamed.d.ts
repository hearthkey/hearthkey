/**
* | output |
* | --- |
* | "unnamed" |
*
* @param {Cli_Login_UnnamedInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const cli_login_unnamed: ((inputs?: Cli_Login_UnnamedInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Cli_Login_UnnamedInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Cli_Login_UnnamedInputs = {};
