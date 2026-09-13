/**
* | output |
* | --- |
* | "That request came from another site and was refused." |
*
* @param {Error_Cross_Site_RequestInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const error_cross_site_request: ((inputs?: Error_Cross_Site_RequestInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Error_Cross_Site_RequestInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Error_Cross_Site_RequestInputs = {};
