/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Error_Body_MalformedInputs */

const en_error_body_malformed = /** @type {(inputs: Error_Body_MalformedInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`The server could not read that request.`)
};

const en_xa2_error_body_malformed = /** @type {(inputs: Error_Body_MalformedInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Ťĥè šèŕѵèŕ çòùłð ñòť ŕèàð ťĥàť ŕèɋùèšť. ъеz ïṅ ŵóяđš ӎöгe]`)
};

/**
* | output |
* | --- |
* | "The server could not read that request." |
*
* @param {Error_Body_MalformedInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const error_body_malformed = /** @type {((inputs?: Error_Body_MalformedInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Error_Body_MalformedInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_error_body_malformed(inputs)
	return en_error_body_malformed(inputs)
});