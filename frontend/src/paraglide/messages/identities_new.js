/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Identities_NewInputs */

const en_identities_new = /** @type {(inputs: Identities_NewInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`New identity`)
};

const en_xa2_identities_new = /** @type {(inputs: Identities_NewInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Ñèŵ ìðèñťìťý ъеz ïṅ]`)
};

/**
* | output |
* | --- |
* | "New identity" |
*
* @param {Identities_NewInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const identities_new = /** @type {((inputs?: Identities_NewInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Identities_NewInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_identities_new(inputs)
	return en_identities_new(inputs)
});