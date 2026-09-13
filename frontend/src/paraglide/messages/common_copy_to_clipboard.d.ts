/**
* | output |
* | --- |
* | "Copy to clipboard" |
*
* @param {Common_Copy_To_ClipboardInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const common_copy_to_clipboard: ((inputs?: Common_Copy_To_ClipboardInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Common_Copy_To_ClipboardInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Common_Copy_To_ClipboardInputs = {};
