/**
* | output |
* | --- |
* | "unavailable" |
*
* @param {Status_Database_UnavailableInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const status_database_unavailable: ((inputs?: Status_Database_UnavailableInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Status_Database_UnavailableInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Status_Database_UnavailableInputs = {};
