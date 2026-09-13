/**
* | output |
* | --- |
* | "just now" |
*
* @param {Time_Just_NowInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const time_just_now: ((inputs?: Time_Just_NowInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Time_Just_NowInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Time_Just_NowInputs = {};
