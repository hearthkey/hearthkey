/**
* | output |
* | --- |
* | "Copy token" |
*
* @param {Cli_Login_Copy_TokenInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const cli_login_copy_token: ((inputs?: Cli_Login_Copy_TokenInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Cli_Login_Copy_TokenInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Cli_Login_Copy_TokenInputs = {};
