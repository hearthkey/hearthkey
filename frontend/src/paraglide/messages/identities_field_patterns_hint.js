/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Identities_Field_Patterns_HintInputs */

const en_identities_field_patterns_hint = /** @type {(inputs: Identities_Field_Patterns_HintInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`one pattern per line`)
};

const en_xa2_identities_field_patterns_hint = /** @type {(inputs: Identities_Field_Patterns_HintInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[òñè þàťťèŕñ þèŕ łìñè ъеz ïṅ ŵóяđš]`)
};

/**
* | output |
* | --- |
* | "one pattern per line" |
*
* @param {Identities_Field_Patterns_HintInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const identities_field_patterns_hint = /** @type {((inputs?: Identities_Field_Patterns_HintInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Identities_Field_Patterns_HintInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_identities_field_patterns_hint(inputs)
	return en_identities_field_patterns_hint(inputs)
});