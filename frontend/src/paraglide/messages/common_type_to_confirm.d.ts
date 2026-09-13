/**
* | output |
* | --- |
* | "Type <value>{value}</value> to confirm." |
*
* @param {Common_Type_To_ConfirmInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const common_type_to_confirm: ((inputs: Common_Type_To_ConfirmInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Common_Type_To_ConfirmInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Common_Type_To_ConfirmInputs = {
    value: NonNullable<unknown>;
};
