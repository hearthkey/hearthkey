/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Identities_TitleInputs */

const en_identities_title = /** @type {(inputs: Identities_TitleInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`Identities`)
};

const en_xa2_identities_title = /** @type {(inputs: Identities_TitleInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Ìðèñťìťìèš ъеz ïṅ]`)
};

/**
* | output |
* | --- |
* | "Identities" |
*
* @param {Identities_TitleInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const identities_title = /** @type {((inputs?: Identities_TitleInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Identities_TitleInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_identities_title(inputs)
	return en_identities_title(inputs)
});