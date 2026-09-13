/**
* | output |
* | --- |
* | "server {version}" |
*
* @param {Shell_Server_VersionInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const shell_server_version: ((inputs: Shell_Server_VersionInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Shell_Server_VersionInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Shell_Server_VersionInputs = {
    version: NonNullable<unknown>;
};
