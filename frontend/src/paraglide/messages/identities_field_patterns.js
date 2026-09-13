/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Identities_Field_PatternsInputs */

const en_identities_field_patterns = /** @type {(inputs: Identities_Field_PatternsInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`May read`)
};

const en_xa2_identities_field_patterns = /** @type {(inputs: Identities_Field_PatternsInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Ṁàý ŕèàð ъеz]`)
};

/**
* | output |
* | --- |
* | "May read" |
*
* @param {Identities_Field_PatternsInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const identities_field_patterns = /** @type {((inputs?: Identities_Field_PatternsInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Identities_Field_PatternsInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_identities_field_patterns(inputs)
	return en_identities_field_patterns(inputs)
});