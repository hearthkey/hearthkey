/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{ max: NonNullable<unknown> }} Error_Value_Too_LargeInputs */

const en_error_value_too_large = /** @type {(inputs: Error_Value_Too_LargeInputs) => LocalizedString} */ (i) => {
	return /** @type {LocalizedString} */ (`Values are at most ${i?.max} bytes.`)
};

const en_xa2_error_value_too_large = /** @type {(inputs: Error_Value_Too_LargeInputs) => LocalizedString} */ (i) => {
	return /** @type {LocalizedString} */ (`[Ѵàłùèš àŕè àť ɱòšť ${i?.max} ƀýťèš. ъеz ïṅ ŵóяđš]`)
};

/**
* | output |
* | --- |
* | "Values are at most {max} bytes." |
*
* @param {Error_Value_Too_LargeInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const error_value_too_large = /** @type {((inputs: Error_Value_Too_LargeInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Error_Value_Too_LargeInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_error_value_too_large(inputs)
	return en_error_value_too_large(inputs)
});