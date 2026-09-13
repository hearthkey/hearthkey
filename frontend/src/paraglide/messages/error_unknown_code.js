/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{ code: NonNullable<unknown> }} Error_Unknown_CodeInputs */

const en_error_unknown_code = /** @type {(inputs: Error_Unknown_CodeInputs) => LocalizedString} */ (i) => {
	return /** @type {LocalizedString} */ (`Something went wrong (${i?.code}).`)
};

const en_xa2_error_unknown_code = /** @type {(inputs: Error_Unknown_CodeInputs) => LocalizedString} */ (i) => {
	return /** @type {LocalizedString} */ (`[Šòɱèťĥìñĝ ŵèñť ŵŕòñĝ (${i?.code}). ъеz ïṅ ŵóяđš]`)
};

/**
* | output |
* | --- |
* | "Something went wrong ({code})." |
*
* @param {Error_Unknown_CodeInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const error_unknown_code = /** @type {((inputs: Error_Unknown_CodeInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Error_Unknown_CodeInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_error_unknown_code(inputs)
	return en_error_unknown_code(inputs)
});