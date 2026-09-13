/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{ max: NonNullable<unknown> }} Error_Identity_Name_Too_LongInputs */

const en_error_identity_name_too_long = /** @type {(inputs: Error_Identity_Name_Too_LongInputs) => LocalizedString} */ (i) => {
	return /** @type {LocalizedString} */ (`Names are at most ${i?.max} characters.`)
};

const en_xa2_error_identity_name_too_long = /** @type {(inputs: Error_Identity_Name_Too_LongInputs) => LocalizedString} */ (i) => {
	return /** @type {LocalizedString} */ (`[Ñàɱèš àŕè àť ɱòšť ${i?.max} çĥàŕàçťèŕš. ъеz ïṅ ŵóяđš]`)
};

/**
* | output |
* | --- |
* | "Names are at most {max} characters." |
*
* @param {Error_Identity_Name_Too_LongInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const error_identity_name_too_long = /** @type {((inputs: Error_Identity_Name_Too_LongInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Error_Identity_Name_Too_LongInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_error_identity_name_too_long(inputs)
	return en_error_identity_name_too_long(inputs)
});