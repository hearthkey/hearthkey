/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Error_Identity_Name_EmptyInputs */

const en_error_identity_name_empty = /** @type {(inputs: Error_Identity_Name_EmptyInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`A name is required.`)
};

const en_xa2_error_identity_name_empty = /** @type {(inputs: Error_Identity_Name_EmptyInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[À ñàɱè ìš ŕèɋùìŕèð. ъеz ïṅ ŵóяđš]`)
};

/**
* | output |
* | --- |
* | "A name is required." |
*
* @param {Error_Identity_Name_EmptyInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const error_identity_name_empty = /** @type {((inputs?: Error_Identity_Name_EmptyInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Error_Identity_Name_EmptyInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_error_identity_name_empty(inputs)
	return en_error_identity_name_empty(inputs)
});