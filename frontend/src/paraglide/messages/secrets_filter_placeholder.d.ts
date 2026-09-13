/**
* | output |
* | --- |
* | "Filter by prefix, e.g. jellyfin/" |
*
* @param {Secrets_Filter_PlaceholderInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const secrets_filter_placeholder: ((inputs?: Secrets_Filter_PlaceholderInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Secrets_Filter_PlaceholderInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Secrets_Filter_PlaceholderInputs = {};
