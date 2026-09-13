/**
* | output |
* | --- |
* | "Toggle navigation" |
*
* @param {Shell_Toggle_NavigationInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const shell_toggle_navigation: ((inputs?: Shell_Toggle_NavigationInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Shell_Toggle_NavigationInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Shell_Toggle_NavigationInputs = {};
