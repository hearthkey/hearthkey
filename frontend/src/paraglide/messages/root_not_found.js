/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Root_Not_FoundInputs */

const en_root_not_found = /** @type {(inputs: Root_Not_FoundInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`Nothing here.`)
};

const en_xa2_root_not_found = /** @type {(inputs: Root_Not_FoundInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Ñòťĥìñĝ ĥèŕè. ъеz ïṅ]`)
};

/**
* | output |
* | --- |
* | "Nothing here." |
*
* @param {Root_Not_FoundInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const root_not_found = /** @type {((inputs?: Root_Not_FoundInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Root_Not_FoundInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_root_not_found(inputs)
	return en_root_not_found(inputs)
});