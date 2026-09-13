/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Error_Setup_CompleteInputs */

const en_error_setup_complete = /** @type {(inputs: Error_Setup_CompleteInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`The admin account already exists. Sign in instead.`)
};

const en_xa2_error_setup_complete = /** @type {(inputs: Error_Setup_CompleteInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Ťĥè àðɱìñ àççòùñť àłŕèàðý èҳìšťš. Šìĝñ ìñ ìñšťèàð. ъеz ïṅ ŵóяđš ӎöгe ъеz]`)
};

/**
* | output |
* | --- |
* | "The admin account already exists. Sign in instead." |
*
* @param {Error_Setup_CompleteInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const error_setup_complete = /** @type {((inputs?: Error_Setup_CompleteInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Error_Setup_CompleteInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_error_setup_complete(inputs)
	return en_error_setup_complete(inputs)
});