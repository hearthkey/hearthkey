/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Identities_Credentials_DoneInputs */

const en_identities_credentials_done = /** @type {(inputs: Identities_Credentials_DoneInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`I have saved it`)
};

const en_xa2_identities_credentials_done = /** @type {(inputs: Identities_Credentials_DoneInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Ì ĥàѵè šàѵèð ìť ъеz ïṅ]`)
};

/**
* | output |
* | --- |
* | "I have saved it" |
*
* @param {Identities_Credentials_DoneInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const identities_credentials_done = /** @type {((inputs?: Identities_Credentials_DoneInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Identities_Credentials_DoneInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_identities_credentials_done(inputs)
	return en_identities_credentials_done(inputs)
});