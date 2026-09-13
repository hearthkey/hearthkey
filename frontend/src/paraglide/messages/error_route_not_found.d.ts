/**
* | output |
* | --- |
* | "The server does not know that address." |
*
* @param {Error_Route_Not_FoundInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const error_route_not_found: ((inputs?: Error_Route_Not_FoundInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Error_Route_Not_FoundInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Error_Route_Not_FoundInputs = {};
