/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Error_Key_EmptyInputs */

const en_error_key_empty = /** @type {(inputs: Error_Key_EmptyInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`A key is required.`)
};

const en_xa2_error_key_empty = /** @type {(inputs: Error_Key_EmptyInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[À ķèý ìš ŕèɋùìŕèð. ъеz ïṅ ŵóяđš]`)
};

/**
* | output |
* | --- |
* | "A key is required." |
*
* @param {Error_Key_EmptyInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const error_key_empty = /** @type {((inputs?: Error_Key_EmptyInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Error_Key_EmptyInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_error_key_empty(inputs)
	return en_error_key_empty(inputs)
});