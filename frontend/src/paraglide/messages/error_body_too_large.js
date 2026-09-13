/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{ max: NonNullable<unknown> }} Error_Body_Too_LargeInputs */

const en_error_body_too_large = /** @type {(inputs: Error_Body_Too_LargeInputs) => LocalizedString} */ (i) => {
	return /** @type {LocalizedString} */ (`That was too large to send. The limit is ${i?.max} bytes.`)
};

const en_xa2_error_body_too_large = /** @type {(inputs: Error_Body_Too_LargeInputs) => LocalizedString} */ (i) => {
	return /** @type {LocalizedString} */ (`[Ťĥàť ŵàš ťòò łàŕĝè ťò šèñð. Ťĥè łìɱìť ìš ${i?.max} ƀýťèš. ъеz ïṅ ŵóяđš ӎöгe ъеz]`)
};

/**
* | output |
* | --- |
* | "That was too large to send. The limit is {max} bytes." |
*
* @param {Error_Body_Too_LargeInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const error_body_too_large = /** @type {((inputs: Error_Body_Too_LargeInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Error_Body_Too_LargeInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_error_body_too_large(inputs)
	return en_error_body_too_large(inputs)
});