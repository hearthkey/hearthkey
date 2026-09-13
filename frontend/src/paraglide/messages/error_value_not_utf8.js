/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Error_Value_Not_Utf8Inputs */

const en_error_value_not_utf8 = /** @type {(inputs: Error_Value_Not_Utf8Inputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`That value is not valid text.`)
};

const en_xa2_error_value_not_utf8 = /** @type {(inputs: Error_Value_Not_Utf8Inputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Ťĥàť ѵàłùè ìš ñòť ѵàłìð ťèҳť. ъеz ïṅ ŵóяđš]`)
};

/**
* | output |
* | --- |
* | "That value is not valid text." |
*
* @param {Error_Value_Not_Utf8Inputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const error_value_not_utf8 = /** @type {((inputs?: Error_Value_Not_Utf8Inputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Error_Value_Not_Utf8Inputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_error_value_not_utf8(inputs)
	return en_error_value_not_utf8(inputs)
});