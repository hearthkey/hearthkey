/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Error_Already_DecidedInputs */

const en_error_already_decided = /** @type {(inputs: Error_Already_DecidedInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`This request was already decided elsewhere.`)
};

const en_xa2_error_already_decided = /** @type {(inputs: Error_Already_DecidedInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Ťĥìš ŕèɋùèšť ŵàš àłŕèàðý ðèçìðèð èłšèŵĥèŕè. ъеz ïṅ ŵóяđš ӎöгe]`)
};

/**
* | output |
* | --- |
* | "This request was already decided elsewhere." |
*
* @param {Error_Already_DecidedInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const error_already_decided = /** @type {((inputs?: Error_Already_DecidedInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Error_Already_DecidedInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_error_already_decided(inputs)
	return en_error_already_decided(inputs)
});