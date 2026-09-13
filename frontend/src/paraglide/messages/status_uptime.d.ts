/**
* | output |
* | --- |
* | "Uptime" |
*
* @param {Status_UptimeInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const status_uptime: ((inputs?: Status_UptimeInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Status_UptimeInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Status_UptimeInputs = {};
