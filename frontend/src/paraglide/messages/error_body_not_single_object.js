/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Error_Body_Not_Single_ObjectInputs */

const en_error_body_not_single_object = /** @type {(inputs: Error_Body_Not_Single_ObjectInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`The server could not read that request.`)
};

const en_xa2_error_body_not_single_object = /** @type {(inputs: Error_Body_Not_Single_ObjectInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Ťĥè šèŕѵèŕ çòùłð ñòť ŕèàð ťĥàť ŕèɋùèšť. ъеz ïṅ ŵóяđš ӎöгe]`)
};

/**
* | output |
* | --- |
* | "The server could not read that request." |
*
* @param {Error_Body_Not_Single_ObjectInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const error_body_not_single_object = /** @type {((inputs?: Error_Body_Not_Single_ObjectInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Error_Body_Not_Single_ObjectInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_error_body_not_single_object(inputs)
	return en_error_body_not_single_object(inputs)
});