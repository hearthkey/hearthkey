/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Error_Identity_Name_InvalidInputs */

const en_error_identity_name_invalid = /** @type {(inputs: Error_Identity_Name_InvalidInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`A name must be printable text.`)
};

const en_xa2_error_identity_name_invalid = /** @type {(inputs: Error_Identity_Name_InvalidInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[À ñàɱè ɱùšť ƀè þŕìñťàƀłè ťèҳť. ъеz ïṅ ŵóяđš]`)
};

/**
* | output |
* | --- |
* | "A name must be printable text." |
*
* @param {Error_Identity_Name_InvalidInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const error_identity_name_invalid = /** @type {((inputs?: Error_Identity_Name_InvalidInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Error_Identity_Name_InvalidInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_error_identity_name_invalid(inputs)
	return en_error_identity_name_invalid(inputs)
});