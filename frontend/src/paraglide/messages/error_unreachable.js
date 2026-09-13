/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Error_UnreachableInputs */

const en_error_unreachable = /** @type {(inputs: Error_UnreachableInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`The server could not be reached.`)
};

const en_xa2_error_unreachable = /** @type {(inputs: Error_UnreachableInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Ťĥè šèŕѵèŕ çòùłð ñòť ƀè ŕèàçĥèð. ъеz ïṅ ŵóяđš ӎöгe]`)
};

/**
* | output |
* | --- |
* | "The server could not be reached." |
*
* @param {Error_UnreachableInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const error_unreachable = /** @type {((inputs?: Error_UnreachableInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Error_UnreachableInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_error_unreachable(inputs)
	return en_error_unreachable(inputs)
});