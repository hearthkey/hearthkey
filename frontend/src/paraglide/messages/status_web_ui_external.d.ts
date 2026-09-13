/**
* | output |
* | --- |
* | "external at <code>{url}</code>" |
*
* @param {Status_Web_Ui_ExternalInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const status_web_ui_external: ((inputs: Status_Web_Ui_ExternalInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Status_Web_Ui_ExternalInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Status_Web_Ui_ExternalInputs = {
    url: NonNullable<unknown>;
};
