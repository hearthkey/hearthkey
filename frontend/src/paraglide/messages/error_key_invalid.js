/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Error_Key_InvalidInputs */

const en_error_key_invalid = /** @type {(inputs: Error_Key_InvalidInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`A key holds letters, digits, _ . and -, with / between segments; each segment starts with a letter, digit or _.`)
};

const en_xa2_error_key_invalid = /** @type {(inputs: Error_Key_InvalidInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[À ķèý ĥòłðš łèťťèŕš, ðìĝìťš, _ . àñð -, ŵìťĥ / ƀèťŵèèñ šèĝɱèñťš; èàçĥ šèĝɱèñť šťàŕťš ŵìťĥ à łèťťèŕ, ðìĝìť òŕ _. ъеz ïṅ ŵóяđš ӎöгe ъеz ïṅ ŵóяđš ӎöгe ъеz ïṅ ŵóяđš]`)
};

/**
* | output |
* | --- |
* | "A key holds letters, digits, _ . and -, with / between segments; each segment starts with a letter, digit or _." |
*
* @param {Error_Key_InvalidInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const error_key_invalid = /** @type {((inputs?: Error_Key_InvalidInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Error_Key_InvalidInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_error_key_invalid(inputs)
	return en_error_key_invalid(inputs)
});