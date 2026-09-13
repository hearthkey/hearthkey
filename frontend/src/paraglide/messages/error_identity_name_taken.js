/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Error_Identity_Name_TakenInputs */

const en_error_identity_name_taken = /** @type {(inputs: Error_Identity_Name_TakenInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`An identity with that name already exists.`)
};

const en_xa2_error_identity_name_taken = /** @type {(inputs: Error_Identity_Name_TakenInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Àñ ìðèñťìťý ŵìťĥ ťĥàť ñàɱè àłŕèàðý èҳìšťš. ъеz ïṅ ŵóяđš ӎöгe]`)
};

/**
* | output |
* | --- |
* | "An identity with that name already exists." |
*
* @param {Error_Identity_Name_TakenInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const error_identity_name_taken = /** @type {((inputs?: Error_Identity_Name_TakenInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Error_Identity_Name_TakenInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_error_identity_name_taken(inputs)
	return en_error_identity_name_taken(inputs)
});