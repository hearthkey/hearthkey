/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Error_Version_InvalidInputs */

const en_error_version_invalid = /** @type {(inputs: Error_Version_InvalidInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`That version number is not valid.`)
};

const en_xa2_error_version_invalid = /** @type {(inputs: Error_Version_InvalidInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Ťĥàť ѵèŕšìòñ ñùɱƀèŕ ìš ñòť ѵàłìð. ъеz ïṅ ŵóяđš ӎöгe]`)
};

/**
* | output |
* | --- |
* | "That version number is not valid." |
*
* @param {Error_Version_InvalidInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const error_version_invalid = /** @type {((inputs?: Error_Version_InvalidInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Error_Version_InvalidInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_error_version_invalid(inputs)
	return en_error_version_invalid(inputs)
});