/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Error_Body_EmptyInputs */

const en_error_body_empty = /** @type {(inputs: Error_Body_EmptyInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`The request carried nothing.`)
};

const en_xa2_error_body_empty = /** @type {(inputs: Error_Body_EmptyInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Ťĥè ŕèɋùèšť çàŕŕìèð ñòťĥìñĝ. ъеz ïṅ ŵóяđš]`)
};

/**
* | output |
* | --- |
* | "The request carried nothing." |
*
* @param {Error_Body_EmptyInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const error_body_empty = /** @type {((inputs?: Error_Body_EmptyInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Error_Body_EmptyInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_error_body_empty(inputs)
	return en_error_body_empty(inputs)
});