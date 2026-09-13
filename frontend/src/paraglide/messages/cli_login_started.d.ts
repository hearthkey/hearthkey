/**
* | output |
* | --- |
* | "Started" |
*
* @param {Cli_Login_StartedInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const cli_login_started: ((inputs?: Cli_Login_StartedInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Cli_Login_StartedInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Cli_Login_StartedInputs = {};
