/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{ reason: NonNullable<unknown> }} Error_UnavailableInputs */

const en_error_unavailable = /** @type {(inputs: Error_UnavailableInputs) => LocalizedString} */ (i) => {
	return /** @type {LocalizedString} */ (`The server is temporarily unavailable (${i?.reason}). Try again shortly.`)
};

const en_xa2_error_unavailable = /** @type {(inputs: Error_UnavailableInputs) => LocalizedString} */ (i) => {
	return /** @type {LocalizedString} */ (`[Ťĥè šèŕѵèŕ ìš ťèɱþòŕàŕìłý ùñàѵàìłàƀłè (${i?.reason}). Ťŕý àĝàìñ šĥòŕťłý. ъеz ïṅ ŵóяđš ӎöгe ъеz ïṅ]`)
};

/**
* | output |
* | --- |
* | "The server is temporarily unavailable ({reason}). Try again shortly." |
*
* @param {Error_UnavailableInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const error_unavailable = /** @type {((inputs: Error_UnavailableInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Error_UnavailableInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_error_unavailable(inputs)
	return en_error_unavailable(inputs)
});