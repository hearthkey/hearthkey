/**
* | output |
* | --- |
* | "ok" |
*
* @param {Status_Database_OkInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const status_database_ok: ((inputs?: Status_Database_OkInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Status_Database_OkInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Status_Database_OkInputs = {};
