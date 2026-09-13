/**
* | output |
* | --- |
* | "server unreachable" |
*
* @param {Shell_Server_UnreachableInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const shell_server_unreachable: ((inputs?: Shell_Server_UnreachableInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Shell_Server_UnreachableInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Shell_Server_UnreachableInputs = {};
