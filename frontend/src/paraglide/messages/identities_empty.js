/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Identities_EmptyInputs */

const en_identities_empty = /** @type {(inputs: Identities_EmptyInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`No identities yet.`)
};

const en_xa2_identities_empty = /** @type {(inputs: Identities_EmptyInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Ñò ìðèñťìťìèš ýèť. ъеz ïṅ ŵóяđš]`)
};

/**
* | output |
* | --- |
* | "No identities yet." |
*
* @param {Identities_EmptyInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const identities_empty = /** @type {((inputs?: Identities_EmptyInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Identities_EmptyInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_identities_empty(inputs)
	return en_identities_empty(inputs)
});