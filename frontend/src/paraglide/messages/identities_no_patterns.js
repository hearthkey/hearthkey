/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Identities_No_PatternsInputs */

const en_identities_no_patterns = /** @type {(inputs: Identities_No_PatternsInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`nothing`)
};

const en_xa2_identities_no_patterns = /** @type {(inputs: Identities_No_PatternsInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[ñòťĥìñĝ ъеz]`)
};

/**
* | output |
* | --- |
* | "nothing" |
*
* @param {Identities_No_PatternsInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const identities_no_patterns = /** @type {((inputs?: Identities_No_PatternsInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Identities_No_PatternsInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_identities_no_patterns(inputs)
	return en_identities_no_patterns(inputs)
});