/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Error_Cross_Site_RequestInputs */

const en_error_cross_site_request = /** @type {(inputs: Error_Cross_Site_RequestInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`That request came from another site and was refused.`)
};

const en_xa2_error_cross_site_request = /** @type {(inputs: Error_Cross_Site_RequestInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Ťĥàť ŕèɋùèšť çàɱè ƒŕòɱ àñòťĥèŕ šìťè àñð ŵàš ŕèƒùšèð. ъеz ïṅ ŵóяđš ӎöгe ъеz]`)
};

/**
* | output |
* | --- |
* | "That request came from another site and was refused." |
*
* @param {Error_Cross_Site_RequestInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const error_cross_site_request = /** @type {((inputs?: Error_Cross_Site_RequestInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Error_Cross_Site_RequestInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_error_cross_site_request(inputs)
	return en_error_cross_site_request(inputs)
});