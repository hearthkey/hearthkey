/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Error_Path_InvalidInputs */

const en_error_path_invalid = /** @type {(inputs: Error_Path_InvalidInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`That address is not valid.`)
};

const en_xa2_error_path_invalid = /** @type {(inputs: Error_Path_InvalidInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Ťĥàť àððŕèšš ìš ñòť ѵàłìð. ъеz ïṅ ŵóяđš]`)
};

/**
* | output |
* | --- |
* | "That address is not valid." |
*
* @param {Error_Path_InvalidInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const error_path_invalid = /** @type {((inputs?: Error_Path_InvalidInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Error_Path_InvalidInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_error_path_invalid(inputs)
	return en_error_path_invalid(inputs)
});