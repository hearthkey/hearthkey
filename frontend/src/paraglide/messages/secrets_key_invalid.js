/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Secrets_Key_InvalidInputs */

const en_secrets_key_invalid = /** @type {(inputs: Secrets_Key_InvalidInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`Letters, digits, _ . and -, with / between segments.`)
};

const en_xa2_secrets_key_invalid = /** @type {(inputs: Secrets_Key_InvalidInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Łèťťèŕš, ðìĝìťš, _ . àñð -, ŵìťĥ / ƀèťŵèèñ šèĝɱèñťš. ъеz ïṅ ŵóяđš ӎöгe ъеz]`)
};

/**
* | output |
* | --- |
* | "Letters, digits, _ . and -, with / between segments." |
*
* @param {Secrets_Key_InvalidInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const secrets_key_invalid = /** @type {((inputs?: Secrets_Key_InvalidInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Secrets_Key_InvalidInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_secrets_key_invalid(inputs)
	return en_secrets_key_invalid(inputs)
});