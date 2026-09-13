/**
* | output |
* | --- |
* | "Web UI" |
*
* @param {Status_Web_UiInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const status_web_ui: ((inputs?: Status_Web_UiInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Status_Web_UiInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Status_Web_UiInputs = {};
