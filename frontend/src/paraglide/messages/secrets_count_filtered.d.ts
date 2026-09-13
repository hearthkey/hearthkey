/**
* | output |
* | --- |
* | "{shown} of {total} keys" |
*
* @param {Secrets_Count_FilteredInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const secrets_count_filtered: ((inputs: Secrets_Count_FilteredInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Secrets_Count_FilteredInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Secrets_Count_FilteredInputs = {
    shown: NonNullable<unknown>;
    total: NonNullable<unknown>;
};
