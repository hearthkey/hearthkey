/**
* | output |
* | --- |
* | "Every key holds one value, a comment and the history of the values before it. Group keys with slashes, as in <code>{example}</code>; identities are given pre..." |
*
* @param {Secrets_IntroInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const secrets_intro: ((inputs: Secrets_IntroInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Secrets_IntroInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Secrets_IntroInputs = {
    example: NonNullable<unknown>;
};
