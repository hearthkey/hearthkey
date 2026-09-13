/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Error_Value_RequiredInputs */

const en_error_value_required = /** @type {(inputs: Error_Value_RequiredInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`A value is required.`)
};

const en_xa2_error_value_required = /** @type {(inputs: Error_Value_RequiredInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[À ѵàłùè ìš ŕèɋùìŕèð. ъеz ïṅ ŵóяđš]`)
};

/**
* | output |
* | --- |
* | "A value is required." |
*
* @param {Error_Value_RequiredInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const error_value_required = /** @type {((inputs?: Error_Value_RequiredInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Error_Value_RequiredInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_error_value_required(inputs)
	return en_error_value_required(inputs)
});