/**
* | output |
* | --- |
* | "Commit" |
*
* @param {Status_CommitInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const status_commit: ((inputs?: Status_CommitInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Status_CommitInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Status_CommitInputs = {};
