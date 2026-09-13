/**
* | output |
* | --- |
* | "A machine identity signs in with a client id and secret and can read the keys matching its allow patterns, and nothing else. <code>*</code> stands for any ru..." |
*
* @param {Identities_IntroInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const identities_intro: ((inputs?: Identities_IntroInputs, options?: {
    locale?: "en" | "en-XA";
}) => LocalizedString) & import("../runtime.js").MessageMetadata<Identities_IntroInputs, {
    locale?: "en" | "en-XA";
}, {}>;
export type LocalizedString = import("../runtime.js").LocalizedString;
export type Identities_IntroInputs = {};
