/**
* | output |
* | --- |
* | "v{version}" |
*
* @param {Status_Data_Key_ValueInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const status_data_key_value: ((inputs: Status_Data_Key_ValueInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Status_Data_Key_ValueInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Status_Data_Key_ValueInputs = {
    version: NonNullable<unknown>;
};
