/**
* | output |
* | --- |
* | "breadcrumb" |
*
* @param {Common_BreadcrumbInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const common_breadcrumb: ((inputs?: Common_BreadcrumbInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Common_BreadcrumbInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Common_BreadcrumbInputs = {};
