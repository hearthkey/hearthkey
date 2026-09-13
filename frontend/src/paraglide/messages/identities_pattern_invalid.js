/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{ pattern: NonNullable<unknown> }} Identities_Pattern_InvalidInputs */

const en_identities_pattern_invalid = /** @type {(inputs: Identities_Pattern_InvalidInputs) => LocalizedString} */ (i) => {
	return /** @type {LocalizedString} */ (`${i?.pattern} is not a valid pattern. Use letters, digits, _ . - and *, with / between segments.`)
};

const en_xa2_identities_pattern_invalid = /** @type {(inputs: Identities_Pattern_InvalidInputs) => LocalizedString} */ (i) => {
	return /** @type {LocalizedString} */ (`[${i?.pattern} ìš ñòť à ѵàłìð þàťťèŕñ. Ùšè łèťťèŕš, ðìĝìťš, _ . - àñð *, ŵìťĥ / ƀèťŵèèñ šèĝɱèñťš. ъеz ïṅ ŵóяđš ӎöгe ъеz ïṅ ŵóяđš ӎöгe]`)
};

/**
* | output |
* | --- |
* | "{pattern} is not a valid pattern. Use letters, digits, _ . - and *, with / between segments." |
*
* @param {Identities_Pattern_InvalidInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const identities_pattern_invalid = /** @type {((inputs: Identities_Pattern_InvalidInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Identities_Pattern_InvalidInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_identities_pattern_invalid(inputs)
	return en_identities_pattern_invalid(inputs)
});